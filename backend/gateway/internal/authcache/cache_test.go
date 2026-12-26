package authcache

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/token"
)

func TestCache_HitExpireAndInvalidate(t *testing.T) {
	now := time.Unix(1700000000, 0)
	c := New(100, 30*time.Second)
	c.nowFn = func() time.Time { return now }

	var calls atomic.Int32
	loader := func(_ context.Context) (int64, int64, error) {
		calls.Add(1)
		return 42, now.Add(24 * time.Hour).Unix(), nil
	}

	// 1. 首次未命中回源
	uid, err := c.GetOrLoad(context.Background(), "sid_test_1", loader)
	if err != nil || uid != 42 || calls.Load() != 1 {
		t.Fatalf("首次加载失败: uid=%d err=%v calls=%d", uid, err, calls.Load())
	}

	// 2. 30s 内命中 L1，不触发回源
	now = now.Add(15 * time.Second)
	uid, err = c.GetOrLoad(context.Background(), "sid_test_1", loader)
	if err != nil || uid != 42 || calls.Load() != 1 {
		t.Fatalf("应命中 L1 缓存: uid=%d err=%v calls=%d", uid, err, calls.Load())
	}

	// 3. 收到 Pub/Sub 按 tokenHash 失效事件后立刻失效
	c.handleEvent(redisx.SessionInvalidateEvent{
		TokenHash: token.Hash("sid_test_1"),
	}.Marshal())
	uid, err = c.GetOrLoad(context.Background(), "sid_test_1", loader)
	if err != nil || uid != 42 || calls.Load() != 2 {
		t.Fatalf("token 失效后应重新回源: uid=%d err=%v calls=%d", uid, err, calls.Load())
	}

	// 4. 超过 30s TTL 后自动过期回源
	now = now.Add(31 * time.Second)
	uid, err = c.GetOrLoad(context.Background(), "sid_test_1", loader)
	if err != nil || uid != 42 || calls.Load() != 3 {
		t.Fatalf("L1 过期后应重新回源: uid=%d err=%v calls=%d", uid, err, calls.Load())
	}
}

func TestCache_NegativeCacheIsolatedFromPositiveCache(t *testing.T) {
	now := time.Unix(1700000000, 0)
	c := New(3, 30*time.Second)
	c.maxNegEntries = 4
	c.negTTL = 5 * time.Second
	c.nowFn = func() time.Time { return now }

	// 1. 先塞满 3 个正常在线用户的正缓存
	for i := 1; i <= 3; i++ {
		uid := int64(100 + i)
		_, err := c.GetOrLoad(context.Background(), fmt.Sprintf("valid_%d", i), func(_ context.Context) (int64, int64, error) {
			return uid, now.Add(time.Hour).Unix(), nil
		})
		if err != nil {
			t.Fatalf("preload valid_%d failed: %v", i, err)
		}
	}

	// 2. 同一无效 Token 在 5s 内连续请求 10 次：仅第 1 次回源，后 9 次由负缓存直接拦截
	var badCalls atomic.Int32
	badLoader := func(_ context.Context) (int64, int64, error) {
		badCalls.Add(1)
		return 0, 0, errx.ErrUnauthenticated
	}
	for range 10 {
		_, err := c.GetOrLoad(context.Background(), "invalid_fixed_tok", badLoader)
		if !errors.Is(err, errx.ErrUnauthenticated) {
			t.Fatalf("expected ErrUnauthenticated, got %v", err)
		}
	}
	if badCalls.Load() != 1 {
		t.Fatalf("expected invalid token to hit RPC only once within 5s, got %d", badCalls.Load())
	}

	// 3. 轰炸 20 个不同的假 Token（远超 maxNegEntries=4 和 maxEntries=3）：
	//    - 负缓存大小严格限制在 4 以内；
	//    - 之前存入的 3 个正常用户正缓存 100% 存活、0 条被挤出！
	for i := range 20 {
		_, _ = c.GetOrLoad(context.Background(), fmt.Sprintf("random_bad_%d", i), badLoader)
	}
	if len(c.negItems) > 4 {
		t.Fatalf("expected negative cache bounded at 4, got %d", len(c.negItems))
	}
	for i := 1; i <= 3; i++ {
		uid, err := c.GetOrLoad(context.Background(), fmt.Sprintf("valid_%d", i), func(_ context.Context) (int64, int64, error) {
			t.Fatalf("positive entry valid_%d was evicted by negative cache pollution!", i)
			return 0, 0, nil
		})
		if err != nil || uid != int64(100+i) {
			t.Fatalf("expected positive cache hit for valid_%d, got uid=%d err=%v", i, uid, err)
		}
	}

	// 4. 5xx / 网络瞬断错误绝不写入负缓存，避免短暂抖动误踢正常用户
	var transientCalls atomic.Int32
	for range 2 {
		_, _ = c.GetOrLoad(context.Background(), "transient_tok", func(_ context.Context) (int64, int64, error) {
			transientCalls.Add(1)
			return 0, 0, errx.ErrUnavailable
		})
	}
	if transientCalls.Load() != 2 {
		t.Fatalf("5xx error must NOT be negative-cached, expected 2 loader calls, got %d", transientCalls.Load())
	}

	// 5. 超过 5s 后负缓存自动过期，允许重新回源
	var expireCalls atomic.Int32
	_, _ = c.GetOrLoad(context.Background(), "expiring_bad_tok", func(_ context.Context) (int64, int64, error) {
		expireCalls.Add(1)
		return 0, 0, errx.ErrUnauthenticated
	})
	now = now.Add(6 * time.Second)
	_, _ = c.GetOrLoad(context.Background(), "expiring_bad_tok", func(_ context.Context) (int64, int64, error) {
		expireCalls.Add(1)
		return 0, 0, errx.ErrUnauthenticated
	})
	if expireCalls.Load() != 2 {
		t.Fatalf("expected reload after 5s negative TTL expiry, got %d calls", expireCalls.Load())
	}
}

func TestBuildRedisOptions_TLSAndACL(t *testing.T) {
	plain := BuildRedisOptions(SubscriberOptions{
		Addr:     " 127.0.0.1:6379 ",
		Username: " acl_user ",
		Password: "secret",
		DB:       2,
	})
	if plain.Addr != "127.0.0.1:6379" || plain.Username != "acl_user" || plain.Password != "secret" || plain.DB != 2 || plain.TLSConfig != nil {
		t.Fatalf("unexpected plain redis options: %+v", plain)
	}

	tlsOpt := BuildRedisOptions(SubscriberOptions{
		Addr:      "redis.cloud.internal:6380",
		EnableTLS: true,
	})
	if tlsOpt.TLSConfig == nil || tlsOpt.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected TLS 1.2+ config when EnableTLS=true, got %+v", tlsOpt.TLSConfig)
	}
}

func TestCache_InvalidateDuringLoadSkipsStaleWrite(t *testing.T) {
	now := time.Unix(1700000000, 0)
	c := New(100, 30*time.Second)
	c.nowFn = func() time.Time { return now }

	rawTok := "sid_in_flight_race"
	var revoked atomic.Bool

	// 1. 精确复现 3ms 竞态：loader 已从 Redis 读到“有效”，但在返回执行 c.set 之前收到 Pub/Sub 踢人广播
	uid, err := c.GetOrLoad(context.Background(), rawTok, func(_ context.Context) (int64, int64, error) {
		if revoked.Load() {
			return 0, 0, errx.ErrUnauthenticated
		}
		// 模拟第 2ms：Redis 删除旧 Token 并向网关投递失效事件
		revoked.Store(true)
		c.InvalidateToken(token.Hash(rawTok))
		// 第 3ms：在途旧请求带着第 1ms 查到的旧“有效”结果返回
		return 77, now.Add(time.Hour).Unix(), nil
	})
	if err != nil || uid != 77 {
		t.Fatalf("unexpected in-flight result: uid=%d err=%v", uid, err)
	}

	// 2. 验证旧“有效”结果未被脏写回 L1 正缓存：紧接着的下一笔请求必须重新回源并立即拿到 401
	_, err = c.GetOrLoad(context.Background(), rawTok, func(_ context.Context) (int64, int64, error) {
		if revoked.Load() {
			return 0, 0, errx.ErrUnauthenticated
		}
		return 77, now.Add(time.Hour).Unix(), nil
	})
	if !errors.Is(err, errx.ErrUnauthenticated) {
		t.Fatalf("revoked token must NOT survive in L1 cache after in-flight invalidation, got err=%v", err)
	}
}

func TestCache_UnrelatedInvalidateDoesNotDropOtherUsersLoad(t *testing.T) {
	now := time.Unix(1700000000, 0)
	c := New(100, 30*time.Second)
	c.nowFn = func() time.Time { return now }

	// 用户 B 正在回源加载时，用户 A（或伪造假 Token）触发单点 InvalidateToken
	var loadCalls atomic.Int32
	uid, err := c.GetOrLoad(context.Background(), "sid_user_b", func(_ context.Context) (int64, int64, error) {
		loadCalls.Add(1)
		c.InvalidateToken(token.Hash("sid_user_a"))
		c.InvalidateToken(token.Hash("sid_fake_unknown"))
		return 102, now.Add(time.Hour).Unix(), nil
	})
	if err != nil || uid != 102 {
		t.Fatalf("expected user B load success, got uid=%d err=%v", uid, err)
	}

	// 用户 B 的结果必须成功写入 L1，下一次查询直接命中缓存而不回源
	uid, err = c.GetOrLoad(context.Background(), "sid_user_b", func(_ context.Context) (int64, int64, error) {
		loadCalls.Add(1)
		return 102, now.Add(time.Hour).Unix(), nil
	})
	if err != nil || uid != 102 || loadCalls.Load() != 1 {
		t.Fatalf("unrelated InvalidateToken must NOT block user B caching: uid=%d err=%v calls=%d", uid, err, loadCalls.Load())
	}

	// 但全表 Purge() 仍必须拦截正在回源的所有用户，防止断线重连窗口脏写
	var userCCalls atomic.Int32
	_, err = c.GetOrLoad(context.Background(), "sid_user_c", func(_ context.Context) (int64, int64, error) {
		userCCalls.Add(1)
		c.Purge()
		return 103, now.Add(time.Hour).Unix(), nil
	})
	if err != nil {
		t.Fatalf("unexpected error loading user C: %v", err)
	}
	_, err = c.GetOrLoad(context.Background(), "sid_user_c", func(_ context.Context) (int64, int64, error) {
		userCCalls.Add(1)
		return 103, now.Add(time.Hour).Unix(), nil
	})
	if err != nil || userCCalls.Load() != 2 {
		t.Fatalf("Purge during in-flight load must skip stale cache write, got calls=%d err=%v", userCCalls.Load(), err)
	}

	// 确认 inFlight 清理干净，无内存泄漏
	c.mu.Lock()
	leaked := len(c.inFlight)
	c.mu.Unlock()
	if leaked != 0 {
		t.Fatalf("expected inFlight map to be empty after loads finish, got %d entries", leaked)
	}
}

func TestCache_HandlePubSubItem_ReconnectPurgesL1(t *testing.T) {
	now := time.Unix(1700000000, 0)
	c := New(100, 30*time.Second)
	c.nowFn = func() time.Time { return now }

	var calls atomic.Int32
	loader := func(_ context.Context) (int64, int64, error) {
		calls.Add(1)
		return 88, now.Add(time.Hour).Unix(), nil
	}

	// 写入 L1 缓存
	if uid, err := c.GetOrLoad(context.Background(), "sid_reconnect_test", loader); err != nil || uid != 88 {
		t.Fatalf("initial load failed: uid=%d err=%v", uid, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 loader call, got %d", calls.Load())
	}

	// 模拟 go-redis 断线自动重连后推送 *goredis.Subscription{Kind: "subscribe"}
	c.handlePubSubItem(&goredis.Subscription{
		Kind:    "subscribe",
		Channel: redisx.ChannelAuthSessionInvalidate,
		Count:   1,
	})

	// 重连后 L1 必须已清空，下一次请求必须重新回源
	if _, err := c.GetOrLoad(context.Background(), "sid_reconnect_test", loader); err != nil {
		t.Fatalf("reload after purge failed: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected L1 cache purge on reconnect subscribe event, loader calls=%d", calls.Load())
	}
}
