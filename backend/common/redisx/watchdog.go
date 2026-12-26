package redisx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/threading"
)

const (
	// DefaultWatchdogTTL 看门狗分布式锁默认过期时间（90s = 3 × 30s，允许连续 2 次 Redis 抖动续期失败仍不丢锁）。
	DefaultWatchdogTTL = 90 * time.Second
	// DefaultWatchdogRenewInterval 看门狗默认续期间隔（30s）。
	DefaultWatchdogRenewInterval = 30 * time.Second
	// defaultLockOpTimeout 单次加锁/续期/释放 Redis 操作的独立超时，避免 Redis 阻塞拖死业务或看门狗协程。
	defaultLockOpTimeout = 3 * time.Second
)

// luaLockAcquire 仅当键不存在时加锁（SET NX PX），防止覆盖已有持有者。
const luaLockAcquire = `
if redis.call('SET', KEYS[1], ARGV[1], 'PX', tonumber(ARGV[2]), 'NX') then
	return 1
end
return 0
`

// luaLockRenew 纯续租脚本：仅当当前键仍存在且 value 与自身 token 一致时才 PEXPIRE，
// 绝不会在锁过期并被他人释放后重新建锁，彻底杜绝旧 watchdog 误抢锁。
const luaLockRenew = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
	return redis.call('PEXPIRE', KEYS[1], tonumber(ARGV[2]))
end
return 0
`

// luaLockRelease 原子释放锁：仅当 value 匹配时删除，防止误删其他持有者的锁。
const luaLockRelease = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
	return redis.call('DEL', KEYS[1])
end
return 0
`

// redisLockImpl 抽象分布式锁的加锁、纯续期与释放接口，便于通用看门狗编写离线单元测试。
type redisLockImpl interface {
	AcquireCtx(ctx context.Context) (bool, error)
	RenewCtx(ctx context.Context) (bool, error)
	ReleaseCtx(ctx context.Context) (bool, error)
}

type luaRedisLock struct {
	rds   *redis.Redis
	key   string
	token string
	ttlMs int64
}

func newLuaRedisLock(rds *redis.Redis, key string, ttl time.Duration) (*luaRedisLock, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	ttlMs := ttl.Milliseconds()
	if ttlMs <= 0 {
		ttlMs = 1000
	}
	return &luaRedisLock{
		rds:   rds,
		key:   key,
		token: hex.EncodeToString(raw[:]),
		ttlMs: ttlMs,
	}, nil
}

func (l *luaRedisLock) AcquireCtx(ctx context.Context) (bool, error) {
	res, err := l.rds.EvalCtx(ctx, luaLockAcquire, []string{l.key}, l.token, l.ttlMs)
	if err != nil {
		return false, err
	}
	return ParseInt64(res) == 1, nil
}

func (l *luaRedisLock) RenewCtx(ctx context.Context) (bool, error) {
	res, err := l.rds.EvalCtx(ctx, luaLockRenew, []string{l.key}, l.token, l.ttlMs)
	if err != nil {
		return false, err
	}
	return ParseInt64(res) == 1, nil
}

func (l *luaRedisLock) ReleaseCtx(ctx context.Context) (bool, error) {
	res, err := l.rds.EvalCtx(ctx, luaLockRelease, []string{l.key}, l.token)
	if err != nil {
		return false, err
	}
	return ParseInt64(res) == 1, nil
}

// WatchdogLock 基于 Lua 原子加锁/纯续期/释放脚本封装的自动续期分布式锁（看门狗）。
//
// 设计要点：
//   - 加锁使用 SET NX PX，续期仅当 token 匹配时执行 PEXPIRE，绝不在锁丢失后重新抢锁；
//   - 首次加锁与每次续期/释放均受 opTimeout（默认 3s）保护，不因调用方长 ctx 无限卡死；
//   - 看门狗协程绑定业务 ctx（例如带 15 分钟总超时的 runCtx），业务超时或取消后自动退出；
//   - Release() 幂等：先停止并等待看门狗协程彻底退出后再释放锁，杜绝竞态与 goroutine 泄漏。
type WatchdogLock struct {
	key         string
	impl        redisLockImpl
	opTimeout   time.Duration
	cancelRenew context.CancelFunc
	done        chan struct{}

	releaseOnce sync.Once
	released    bool
	releaseErr  error
}

// AcquireWithWatchdog 原子加锁并在成功后自动启动后台看门狗续期协程。
//
// 参数约定：
//   - ctx：绑定业务生命周期（必须为可取消或带超时的上下文），ctx 结束后看门狗自动退出；
//   - ttl <= 0 时默认使用 DefaultWatchdogTTL（90s）；
//   - renewInterval <= 0 或 renewInterval >= ttl 时自动按 ttl/3 计算（确保允许连续失败 2 次仍不丢锁）。
//
// 当 acquired == true 时返回非空 *WatchdogLock，调用方务必 defer lock.Release()。
func AcquireWithWatchdog(
	ctx context.Context,
	rds *redis.Redis,
	key string,
	ttl time.Duration,
	renewInterval time.Duration,
) (*WatchdogLock, bool, error) {
	if rds == nil {
		return nil, false, errors.New("redis client is nil")
	}
	if key == "" {
		return nil, false, errors.New("lock key is empty")
	}

	ttl, renewInterval = normalizeWatchdogDurations(ttl, renewInterval)
	rl, err := newLuaRedisLock(rds, key, ttl)
	if err != nil {
		return nil, false, err
	}
	return acquireWithWatchdogImpl(ctx, key, rl, renewInterval, defaultLockOpTimeout)
}

func normalizeWatchdogDurations(ttl, renewInterval time.Duration) (time.Duration, time.Duration) {
	if ttl <= 0 {
		ttl = DefaultWatchdogTTL
	}
	if renewInterval <= 0 || renewInterval >= ttl {
		renewInterval = ttl / 3
		if renewInterval <= 0 {
			renewInterval = time.Second
		}
	}
	return ttl, renewInterval
}

func acquireWithWatchdogImpl(
	ctx context.Context,
	key string,
	impl redisLockImpl,
	renewInterval time.Duration,
	opTimeout time.Duration,
) (*WatchdogLock, bool, error) {
	if opTimeout <= 0 {
		opTimeout = defaultLockOpTimeout
	}
	initCtx, initCancel := context.WithTimeout(ctx, opTimeout)
	acquired, err := impl.AcquireCtx(initCtx)
	initCancel()
	if err != nil {
		// 若 Redis 侧实际已写入但回包超时或父 ctx 取消，做一次短超时 best-effort 补偿释放
		// （luaLockRelease 校验 token 归属，绝不误删其他持有者的锁），防止遗留最长 90s 的幽灵锁。
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), min(opTimeout, time.Second))
		_, _ = impl.ReleaseCtx(cleanupCtx)
		cleanupCancel()
		return nil, false, err
	}
	if !acquired {
		return nil, false, nil
	}

	renewCtx, cancelRenew := context.WithCancel(ctx)
	wl := &WatchdogLock{
		key:         key,
		impl:        impl,
		opTimeout:   opTimeout,
		cancelRenew: cancelRenew,
		done:        make(chan struct{}),
	}

	threading.GoSafe(func() {
		defer close(wl.done)
		wl.renewLoop(renewCtx, renewInterval)
	})
	return wl, true, nil
}

func (l *WatchdogLock) renewLoop(renewCtx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-renewCtx.Done():
			return
		case <-ticker.C:
			opCtx, cancel := context.WithTimeout(renewCtx, l.opTimeout)
			ok, err := l.impl.RenewCtx(opCtx)
			cancel()
			if err != nil {
				// Redis 瞬时抖动时记录日志并继续等待下一轮 tick（ttl=3*interval 允许连续失败 2 次）
				if renewCtx.Err() == nil {
					logx.WithContext(renewCtx).Errorf("redisx watchdog 续期失败 (key=%s): %v", l.key, err)
				}
				continue
			}
			if !ok {
				// 锁已过期或被其他持有者接管，立即停止续期（绝不重新抢锁）
				logx.WithContext(renewCtx).Errorf("redisx watchdog 续期失败，锁已失效或被其他持有者占用，停止续期 (key=%s)", l.key)
				return
			}
		}
	}
}

// Release 停止后台看门狗续期协程并原子释放 Redis 锁（幂等，重复调用安全）。
func (l *WatchdogLock) Release() (bool, error) {
	if l == nil {
		return false, nil
	}
	l.releaseOnce.Do(func() {
		// 先终止并等待续期协程彻底退出，避免释放瞬间发生并发续期
		l.cancelRenew()
		<-l.done

		unlockCtx, cancel := context.WithTimeout(context.Background(), l.opTimeout)
		defer cancel()
		l.released, l.releaseErr = l.impl.ReleaseCtx(unlockCtx)
	})
	return l.released, l.releaseErr
}
