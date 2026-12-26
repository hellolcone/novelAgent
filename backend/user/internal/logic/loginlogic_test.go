package logic

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/dberr"
	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/user/internal/model"
	"novelagent/user/pb"
)

// fakeEvaler 在内存中精确模拟本包 3 个 IP 限流 Lua 脚本的行为，用于无外部 Redis 依赖的离线单元测试。
type fakeEvaler struct {
	mu       sync.Mutex
	counters map[string]int64
	ttls     map[string]int
}

func newFakeEvaler() *fakeEvaler {
	return &fakeEvaler{
		counters: make(map[string]int64),
		ttls:     make(map[string]int),
	}
}

func (f *fakeEvaler) EvalCtx(_ context.Context, script string, keys []string, args ...any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch script {
	case redisx.LuaAcquireFixedWindow:
		key := keys[0]
		limit := int64(args[0].(int))
		ttl := args[1].(int)
		if f.counters[key] >= limit {
			return int64(0), nil
		}
		f.counters[key]++
		if f.counters[key] == 1 {
			f.ttls[key] = ttl
		}
		return int64(1), nil

	case luaCheckAndAcquireIPLogin:
		banKey, tryKey, failKey := keys[0], keys[1], keys[2]
		limit := int64(args[0].(int))
		ttl := args[1].(int)
		captchaThreshold := int64(args[2].(int))
		if _, banned := f.counters[banKey]; banned {
			return int64(-1), nil
		}
		if f.counters[tryKey] >= limit {
			return int64(0), nil
		}
		f.counters[tryKey]++
		if f.counters[tryKey] == 1 {
			f.ttls[tryKey] = ttl
		}
		if f.counters[failKey] >= captchaThreshold {
			return int64(2), nil
		}
		return int64(1), nil

	case luaRecordIPLoginFailure:
		failKey, banKey := keys[0], keys[1]
		limit := int64(args[0].(int))
		failTTL := args[1].(int)
		banTTL := args[2].(int)
		f.counters[failKey]++
		if f.counters[failKey] == 1 {
			f.ttls[failKey] = failTTL
		}
		if f.counters[failKey] >= limit {
			f.counters[banKey] = 1
			f.ttls[banKey] = banTTL
			delete(f.counters, failKey)
			delete(f.ttls, failKey)
			return int64(1), nil
		}
		return int64(0), nil

	default:
		return nil, errors.New("unexpected lua script in test")
	}
}

func (f *fakeEvaler) keyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.counters)
}

func (f *fakeEvaler) resetKey(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.counters, key)
	delete(f.ttls, key)
}

func TestIsBoundSafeIP(t *testing.T) {
	cases := []struct {
		clientIP    string
		lastLoginIP string
		want        bool
	}{
		{"198.51.100.7", "198.51.100.7", true},
		{"198.51.100.8", "198.51.100.7", false},
		{"", "198.51.100.7", false},
		{"198.51.100.7", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		if got := isBoundSafeIP(tc.clientIP, tc.lastLoginIP); got != tc.want {
			t.Errorf("isBoundSafeIP(%q, %q) = %v, want %v", tc.clientIP, tc.lastLoginIP, got, tc.want)
		}
	}
}

func TestLoginSecurityConstants(t *testing.T) {
	if maxLoginTriesPerIPMinute != 15 || loginIPTryWindowSec != 60 {
		t.Fatalf("expected IP try limit 15/60s, got %d/%ds", maxLoginTriesPerIPMinute, loginIPTryWindowSec)
	}
	if maxLoginFailsPerIP != 20 || loginIPFailWindowSec != 15*60 || loginIPBanSec != 15*60 {
		t.Fatalf("expected IP fail ban 20/900s->900s, got %d/%d/%d", maxLoginFailsPerIP, loginIPFailWindowSec, loginIPBanSec)
	}
	if maxLoginFailures != 5 {
		t.Fatalf("expected maxLoginFailures=5, got %d", maxLoginFailures)
	}
	if maxDailyRegistrationsPerIP != 20 || maxRegisterTriesPerWindow != 20 {
		t.Fatalf("expected register caps to be 20 after captcha enabled, got daily=%d window=%d", maxDailyRegistrationsPerIP, maxRegisterTriesPerWindow)
	}
	if lockLevel1Duration != 24*time.Hour || lockLevel2Duration != 7*24*time.Hour {
		t.Fatalf("unexpected lock durations: l1=%v l2=%v", lockLevel1Duration, lockLevel2Duration)
	}
	if lockLevel1RedisTTL <= lockLevel1DurationSec || lockLevel2RedisTTL <= lockLevel2DurationSec {
		t.Fatalf("expected redis observation TTL longer than lock duration")
	}
	if lockLevel1DurationSec != 86400 || lockLevel2DurationSec != 7*86400 {
		t.Fatalf("unexpected lock duration secs: l1=%d l2=%d", lockLevel1DurationSec, lockLevel2DurationSec)
	}
}

func TestIPLoginMinuteRateLimit(t *testing.T) {
	ctx := context.Background()
	logger := logx.WithContext(ctx)
	evaler := newFakeEvaler()
	ip1 := "203.0.113.10"
	ip2 := "203.0.113.11"

	for i := 1; i <= maxLoginTriesPerIPMinute; i++ {
		needCaptcha, err := checkIPLoginLimitWithEvaler(ctx, evaler, logger, ip1)
		if err != nil || needCaptcha {
			t.Fatalf("attempt %d should pass without captcha, got needCaptcha=%v err=%v", i, needCaptcha, err)
		}
	}
	if _, err := checkIPLoginLimitWithEvaler(ctx, evaler, logger, ip1); !errors.Is(err, errx.ErrLoginRateLimited) {
		t.Fatalf("attempt %d should hit ErrLoginRateLimited, got: %v", maxLoginTriesPerIPMinute+1, err)
	}
	// 其他正常用户 IP 不受影响
	if needCaptcha, err := checkIPLoginLimitWithEvaler(ctx, evaler, logger, ip2); err != nil || needCaptcha {
		t.Fatalf("other IP should not be rate limited, got needCaptcha=%v err=%v", needCaptcha, err)
	}
}

func TestIPLoginCumulativeFailureBan(t *testing.T) {
	ctx := context.Background()
	logger := logx.WithContext(ctx)
	evaler := newFakeEvaler()
	attackerIP := "198.51.100.99"

	// 模拟 15 分钟内跨多个不同分钟窗口累计失败满 20 次（例如每分钟试 5 次错密/未知邮箱，连续 4 分钟）
	for i := 1; i <= maxLoginFailsPerIP; i++ {
		needCaptcha, err := checkIPLoginLimitWithEvaler(ctx, evaler, logger, attackerIP)
		if err != nil {
			t.Fatalf("pre-ban attempt %d should pass, got: %v", i, err)
		}
		// 累计失败 >= 2 次后（即第 3 次尝试起）必须按需触发图形验证码
		wantCaptcha := i > loginCaptchaFailThreshold
		if needCaptcha != wantCaptcha {
			t.Fatalf("attempt %d: needCaptcha=%v, want %v", i, needCaptcha, wantCaptcha)
		}
		if err := recordIPLoginFailureWithEvaler(ctx, evaler, logger, attackerIP); err != nil {
			t.Fatalf("recordIPLoginFailure %d failed: %v", i, err)
		}
		if i%5 == 0 {
			// 模拟跨过 1 分钟尝试窗口（iptry 过期重置），但 15 分钟 ipfail 仍持续累计
			evaler.resetKey("auth:login:iptry:" + redisx.HashIP(attackerIP))
		}
	}

	// 第 21 次请求在查库与 bcrypt 之前即被 15 分钟 IP 封禁直接拦截
	_, err := checkIPLoginLimitWithEvaler(ctx, evaler, logger, attackerIP)
	if !errors.Is(err, errx.ErrTooManyLoginAttempts) {
		t.Fatalf("expected ErrTooManyLoginAttempts after %d failures, got: %v", maxLoginFailsPerIP, err)
	}
}

type brokenEvaler struct {
	failAfter int
	calls     int
}

func (b *brokenEvaler) EvalCtx(_ context.Context, _ string, _ []string, _ ...any) (any, error) {
	b.calls++
	if b.calls > b.failAfter {
		return nil, errors.New("dial tcp 127.0.0.1:6379: connection refused")
	}
	return int64(1), nil
}

func TestRedisOutageFailClosed(t *testing.T) {
	ctx := context.Background()
	logger := logx.WithContext(ctx)
	ip := "198.51.100.42"

	// 1. 登录前置 IP 限流：Redis 故障或未初始化时直接返回 ErrUnavailable（503），不放行进入 PG 与 bcrypt
	if _, err := checkIPLoginLimitWithEvaler(ctx, &brokenEvaler{}, logger, ip); !errors.Is(err, errx.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on checkIPLoginLimit Redis failure, got: %v", err)
	}
	if _, err := checkIPLoginLimitWithEvaler(ctx, nil, logger, ip); !errors.Is(err, errx.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on nil evaler, got: %v", err)
	}

	// 2. 登录中途 Redis 故障：失败计数直接返回 ErrUnavailable，不降级放行
	if err := recordIPLoginFailureWithEvaler(ctx, &brokenEvaler{}, logger, ip); !errors.Is(err, errx.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on recordIPLoginFailure Redis failure, got: %v", err)
	}

	// 3. 注册短窗防刷（第 1 次 Redis 调用）与每日配额预占（第 2 次 Redis 调用）任一故障均直接拦截，不落库建号
	reserved, err := acquireRegisterQuotaWithEvaler(ctx, &brokenEvaler{failAfter: 0}, logger, ip, "auth:reg:ip:test")
	if reserved || !errors.Is(err, errx.ErrUnavailable) {
		t.Fatalf("expected (false, ErrUnavailable) when register short-window Redis fails, got (%v, %v)", reserved, err)
	}
	reserved, err = acquireRegisterQuotaWithEvaler(ctx, &brokenEvaler{failAfter: 1}, logger, ip, "auth:reg:ip:test")
	if reserved || !errors.Is(err, errx.ErrUnavailable) {
		t.Fatalf("expected (false, ErrUnavailable) when register daily-quota Redis fails, got (%v, %v)", reserved, err)
	}
}

func TestBcryptConcurrencyGuard(t *testing.T) {
	// 1. 校验并发上限严格受控（容量为 2 时，并发峰值绝不超过 2）
	sem := make(chan struct{}, 2)
	var active atomic.Int32
	var maxActive atomic.Int32
	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := runWithBcryptLimit(context.Background(), sem, time.Second, func() error {
				cur := active.Add(1)
				for {
					prev := maxActive.Load()
					if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(15 * time.Millisecond)
				active.Add(-1)
				return nil
			})
			if err != nil {
				t.Errorf("unexpected error under sufficient wait timeout: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := maxActive.Load(); got > 2 {
		t.Fatalf("expected max active concurrency <= 2, got %d", got)
	}

	// 2. 校验槽位打满且排队超时时快速返回 ErrAuthBusy
	fullSem := make(chan struct{}, 1)
	fullSem <- struct{}{}
	err := runWithBcryptLimit(context.Background(), fullSem, 20*time.Millisecond, func() error {
		t.Fatal("fn should not run when semaphore is full")
		return nil
	})
	if !errors.Is(err, errx.ErrAuthBusy) {
		t.Fatalf("expected ErrAuthBusy on queue timeout, got: %v", err)
	}

	// 3. 校验已取消的 context 立即放弃，不消耗算力
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	err = runWithBcryptLimit(canceledCtx, make(chan struct{}, 1), time.Second, func() error {
		t.Fatal("fn should not run when context is already canceled")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got: %v", err)
	}
}

func TestGenerateAndComparePasswordWithLimit(t *testing.T) {
	ctx := context.Background()
	hash, err := generatePasswordHashWithLimit(ctx, []byte("CorrectHorseBattery9!"))
	if err != nil {
		t.Fatalf("generatePasswordHashWithLimit failed: %v", err)
	}

	matched, err := comparePasswordWithLimit(ctx, hash, []byte("CorrectHorseBattery9!"))
	if err != nil || !matched {
		t.Fatalf("expected password match (true, nil), got (%v, %v)", matched, err)
	}

	matched, err = comparePasswordWithLimit(ctx, hash, []byte("WrongPassword123"))
	if err != nil || matched {
		t.Fatalf("expected password mismatch (false, nil), got (%v, %v)", matched, err)
	}

	// 验证恰好 72 字节密码 + 额外后缀时，底层直接拒绝而不会触发 bcrypt 静默截断绕过
	exact72 := make([]byte, maxPasswordBytes)
	for i := range exact72 {
		exact72[i] = 'a'
	}
	hash72, err := generatePasswordHashWithLimit(ctx, exact72)
	if err != nil {
		t.Fatalf("generatePasswordHashWithLimit(72B) failed: %v", err)
	}
	if ok, err := comparePasswordWithLimit(ctx, hash72, exact72); err != nil || !ok {
		t.Fatalf("expected exact 72B password match, got ok=%v err=%v", ok, err)
	}
	withSuffix := append(append([]byte(nil), exact72...), "EXTRA"...)
	if ok, err := comparePasswordWithLimit(ctx, hash72, withSuffix); err != nil || ok {
		t.Fatalf("password > 72B must NOT match via bcrypt truncation, got ok=%v err=%v", ok, err)
	}
}

func TestRegisterCreateThenIssueSession(t *testing.T) {
	ctx := context.Background()

	committedEmails := make(map[string]int64)
	var nextID int64

	fakeCreate := func(_ context.Context, u *model.User) error {
		if _, exists := committedEmails[u.Email]; exists {
			return dberr.ErrDuplicate
		}
		nextID++
		u.ID = nextID
		committedEmails[u.Email] = u.ID
		return nil
	}

	// 1. 正常注册：先提交 PG 用户记录，再在事务外签发 Redis 会话
	var refunds int
	sess, err := createUserAndIssueSession(
		ctx,
		fakeCreate,
		func(_ context.Context, uid int64, _ string) (*pb.SessionToken, error) {
			if committedEmails["author@example.com"] != uid {
				t.Fatalf("user must already be committed in PG before Tokens.Issue runs")
			}
			return &pb.SessionToken{Token: "sid_ok_token"}, nil
		},
		func() { refunds++ },
		&model.User{Email: "author@example.com"},
	)
	if err != nil || sess == nil || sess.Token != "sid_ok_token" {
		t.Fatalf("register should succeed, got sess=%v err=%v", sess, err)
	}
	if refunds != 0 {
		t.Fatalf("successful register must not refund quota, got %d", refunds)
	}

	// 2. 重复注册已存在邮箱：映射为 ErrEmailExists，归还预占配额，且不调用 Tokens.Issue
	_, err = createUserAndIssueSession(
		ctx,
		fakeCreate,
		func(_ context.Context, _ int64, _ string) (*pb.SessionToken, error) {
			t.Fatal("Tokens.Issue must not run on duplicate email")
			return nil, nil
		},
		func() { refunds++ },
		&model.User{Email: "author@example.com"},
	)
	if !errors.Is(err, errx.ErrEmailExists) || refunds != 1 {
		t.Fatalf("expected ErrEmailExists and 1 quota refund, err=%v refunds=%d", err, refunds)
	}

	// 3. 建号成功但 Redis Tokens.Issue 失败：返回错误，保留已提交用户记录，不退还已消耗的建号配额
	issueFailErr := errors.New("redis write timeout")
	_, err = createUserAndIssueSession(
		ctx,
		fakeCreate,
		func(_ context.Context, _ int64, _ string) (*pb.SessionToken, error) {
			return nil, issueFailErr
		},
		func() { refunds++ },
		&model.User{Email: "redisdown@example.com"},
	)
	if !errors.Is(err, issueFailErr) {
		t.Fatalf("expected issueFailErr, got: %v", err)
	}
	if _, committed := committedEmails["redisdown@example.com"]; !committed {
		t.Fatal("user row should remain committed when Tokens.Issue fails outside transaction")
	}
	if refunds != 1 {
		t.Fatalf("quota must not be refunded after user row is committed, got %d", refunds)
	}
}

func TestPersistAccountLockTier_FallbackAndWithoutCancel(t *testing.T) {
	now := time.Unix(1700000000, 0)
	logger := logx.WithContext(context.Background())

	// 1. 第 3 阶永久封禁时，即便调用方 ctx 已被客户端掐断取消，且 PG Ban 持续失败：
	//    - Ban 必须收到未被取消的独立 ctx 且自动重试 1 次（共 2 次）；
	//    - 绝不删除 Redis 兜底锁（delCalled == 0），防止账号被“洗白解封”；
	//    - 依然必须吊销全端在线会话（revokeCalled == 1）。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	var banCalls, delCalls, revokeCalls int
	persistAccountLockTier(
		canceledCtx, logger, 3, 42, "auth:login:acc:42", "203.0.113.8", now,
		nil,
		func(ctx context.Context, uid int64, _ time.Time) error {
			if ctx.Err() != nil {
				t.Fatalf("Ban received canceled ctx: %v", ctx.Err())
			}
			banCalls++
			return errors.New("pg down")
		},
		func(ctx context.Context, uid int64) error {
			if ctx.Err() != nil {
				t.Fatalf("RevokeAll received canceled ctx: %v", ctx.Err())
			}
			revokeCalls++
			return nil
		},
		func(_ context.Context, _ string) error {
			delCalls++
			return nil
		},
	)
	if banCalls != 2 || delCalls != 0 || revokeCalls != 1 {
		t.Fatalf("tier3 PG fail: want ban=2 del=0 revoke=1, got ban=%d del=%d revoke=%d", banCalls, delCalls, revokeCalls)
	}

	// 2. 第 3 阶永久封禁首试抖动、重试 1 次成功：确认 PG 落盘后再清理 Redis 临时兜底锁
	banCalls, delCalls, revokeCalls = 0, 0, 0
	persistAccountLockTier(
		canceledCtx, logger, 3, 42, "auth:login:acc:42", "203.0.113.8", now,
		nil,
		func(_ context.Context, _ int64, _ time.Time) error {
			banCalls++
			if banCalls == 1 {
				return errors.New("transient pg timeout")
			}
			return nil
		},
		func(_ context.Context, _ int64) error {
			revokeCalls++
			return nil
		},
		func(_ context.Context, key string) error {
			if key != "auth:login:acc:42" {
				t.Fatalf("unexpected del key: %q", key)
			}
			delCalls++
			return nil
		},
	)
	if banCalls != 2 || delCalls != 1 || revokeCalls != 1 {
		t.Fatalf("tier3 PG retry ok: want ban=2 del=1 revoke=1, got ban=%d del=%d revoke=%d", banCalls, delCalls, revokeCalls)
	}

	// 3. 第 1 阶封禁同样使用 WithoutCancel，客户端断连无法逃避 PG 落盘
	var lockCalls int
	persistAccountLockTier(
		canceledCtx, logger, 1, 42, "auth:login:acc:42", "203.0.113.8", now,
		func(ctx context.Context, _ int64, until time.Time) error {
			if ctx.Err() != nil {
				t.Fatalf("LockUntil received canceled ctx: %v", ctx.Err())
			}
			if !until.Equal(now.Add(lockLevel1Duration)) {
				t.Fatalf("unexpected lock1 until: %v", until)
			}
			lockCalls++
			return nil
		},
		nil, nil, nil,
	)
	if lockCalls != 1 {
		t.Fatalf("expected 1 LockUntil call, got %d", lockCalls)
	}
}
