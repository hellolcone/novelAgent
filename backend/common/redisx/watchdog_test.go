package redisx

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRedisLock struct {
	acquireFn    func(ctx context.Context) (bool, error)
	renewFn      func(ctx context.Context, call int32) (bool, error)
	releaseFn    func(ctx context.Context) (bool, error)
	acquireCalls atomic.Int32
	renewCalls   atomic.Int32
	releaseCalls atomic.Int32
}

func (f *fakeRedisLock) AcquireCtx(ctx context.Context) (bool, error) {
	f.acquireCalls.Add(1)
	if f.acquireFn != nil {
		return f.acquireFn(ctx)
	}
	return true, nil
}

func (f *fakeRedisLock) RenewCtx(ctx context.Context) (bool, error) {
	n := f.renewCalls.Add(1)
	if f.renewFn != nil {
		return f.renewFn(ctx, n)
	}
	return true, nil
}

func (f *fakeRedisLock) ReleaseCtx(ctx context.Context) (bool, error) {
	f.releaseCalls.Add(1)
	if f.releaseFn != nil {
		return f.releaseFn(ctx)
	}
	return true, nil
}

func TestWatchdogLock_AutoRenewAndIdempotentRelease(t *testing.T) {
	var initHadDeadline atomic.Bool
	fake := &fakeRedisLock{
		acquireFn: func(ctx context.Context) (bool, error) {
			_, ok := ctx.Deadline()
			initHadDeadline.Store(ok)
			return true, nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wl, acquired, err := acquireWithWatchdogImpl(ctx, "test:lock:1", fake, 15*time.Millisecond, 100*time.Millisecond)
	if err != nil || !acquired || wl == nil {
		t.Fatalf("expected lock acquired, got acquired=%v err=%v", acquired, err)
	}
	if !initHadDeadline.Load() {
		t.Fatal("expected initial AcquireCtx to be bounded by opTimeout deadline")
	}

	// 等待至少触发 2 次后台纯续期（且 AcquireCtx 仅首次调用 1 次）
	deadline := time.Now().Add(300 * time.Millisecond)
	for fake.renewCalls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := fake.acquireCalls.Load(); got != 1 {
		t.Fatalf("expected AcquireCtx called exactly once, got %d", got)
	}
	if got := fake.renewCalls.Load(); got < 2 {
		t.Fatalf("expected at least 2 RenewCtx calls, got %d", got)
	}

	// 连续调用两次 Release，应幂等只释放一次，且不再续期
	released1, err1 := wl.Release()
	released2, err2 := wl.Release()
	if err1 != nil || !released1 || err2 != nil || !released2 {
		t.Fatalf("expected idempotent release true/nil, got (%v,%v) and (%v,%v)", released1, err1, released2, err2)
	}
	if got := fake.releaseCalls.Load(); got != 1 {
		t.Fatalf("expected ReleaseCtx called once, got %d", got)
	}

	callsAfterRelease := fake.renewCalls.Load()
	time.Sleep(40 * time.Millisecond)
	if fake.renewCalls.Load() != callsAfterRelease {
		t.Fatalf("expected no renew after Release, before=%d after=%d", callsAfterRelease, fake.renewCalls.Load())
	}
}

func TestWatchdogLock_StopsOnParentContextCancel(t *testing.T) {
	fake := &fakeRedisLock{}
	ctx, cancel := context.WithCancel(context.Background())

	wl, acquired, err := acquireWithWatchdogImpl(ctx, "test:lock:2", fake, 15*time.Millisecond, 100*time.Millisecond)
	if err != nil || !acquired {
		t.Fatalf("expected acquired, got acquired=%v err=%v", acquired, err)
	}

	// 模拟业务 15 分钟超时 / 取消：看门狗协程应自动退出，不泄漏 goroutine
	cancel()
	select {
	case <-wl.done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("watchdog goroutine did not exit after parent ctx cancel")
	}

	// 即使父 ctx 已取消，Release 仍应使用独立超时上下文成功释放锁
	released, err := wl.Release()
	if err != nil || !released {
		t.Fatalf("expected Release to succeed after parent ctx cancel, got released=%v err=%v", released, err)
	}
}

func TestWatchdogLock_AcquireErrorTriggersCompensationRelease(t *testing.T) {
	fake := &fakeRedisLock{
		acquireFn: func(_ context.Context) (bool, error) {
			return false, context.DeadlineExceeded
		},
	}

	wl, acquired, err := acquireWithWatchdogImpl(context.Background(), "test:lock:ghost", fake, 15*time.Millisecond, 100*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || acquired || wl != nil {
		t.Fatalf("expected deadline error without lock, got wl=%v acquired=%v err=%v", wl, acquired, err)
	}
	if got := fake.releaseCalls.Load(); got != 1 {
		t.Fatalf("expected 1 best-effort compensation ReleaseCtx on acquire error, got %d", got)
	}
}

func TestWatchdogLock_ContinuesOnTransientErrorAndStopsWhenLost(t *testing.T) {
	fake := &fakeRedisLock{
		renewFn: func(_ context.Context, call int32) (bool, error) {
			switch call {
			case 1:
				return false, errors.New("redis timeout") // 第一次续期遇到瞬时错误，应继续重试
			case 2:
				return true, nil // 第二次续期恢复成功
			default:
				return false, nil // 锁已过期或被其他持有者接管，应立即停止续期
			}
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	wl, acquired, err := acquireWithWatchdogImpl(ctx, "test:lock:3", fake, 10*time.Millisecond, 100*time.Millisecond)
	if err != nil || !acquired {
		t.Fatalf("expected acquired, got acquired=%v err=%v", acquired, err)
	}
	defer func() { _, _ = wl.Release() }()

	select {
	case <-wl.done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("watchdog did not stop after lock was lost")
	}
	if got := fake.acquireCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 AcquireCtx call, got %d", got)
	}
	if got := fake.renewCalls.Load(); got != 3 {
		t.Fatalf("expected exactly 3 RenewCtx calls, got %d", got)
	}
}
