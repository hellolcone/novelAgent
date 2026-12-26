package redisx

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type stubFixedWindowEvaler struct {
	mu       sync.Mutex
	counts   map[string]int64
	failNext error
}

func newStubFixedWindowEvaler() *stubFixedWindowEvaler {
	return &stubFixedWindowEvaler{
		counts: make(map[string]int64),
	}
}

func (s *stubFixedWindowEvaler) EvalCtx(_ context.Context, script string, keys []string, args ...any) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext != nil {
		return nil, s.failNext
	}
	key := keys[0]
	switch script {
	case LuaAcquireFixedWindow:
		limit := int64(args[0].(int))
		if s.counts[key] >= limit {
			return int64(0), nil
		}
		s.counts[key]++
		return int64(1), nil
	case LuaReleaseFixedWindow:
		if s.counts[key] > 1 {
			s.counts[key]--
			return s.counts[key], nil
		}
		delete(s.counts, key)
		return int64(0), nil
	default:
		return nil, errors.New("unexpected script")
	}
}

func TestHashIP(t *testing.T) {
	if HashIP("") != HashIP("   ") || HashIP("") != HashIP("unknown") {
		t.Fatalf("empty/blank IP should normalize to unknown")
	}
	if HashIP(" 192.0.2.1 ") != HashIP("192.0.2.1") {
		t.Fatalf("HashIP should trim whitespace")
	}
	if HashIP("192.0.2.1") == HashIP("192.0.2.2") {
		t.Fatalf("distinct IPs should produce distinct hashes")
	}
}

func TestAcquireAndReleaseFixedWindow(t *testing.T) {
	ctx := context.Background()

	// nil evaler -> Fail-Closed
	if allowed, err := AcquireFixedWindow(ctx, nil, "k", 3, 60); allowed || !errors.Is(err, ErrNilEvaler) {
		t.Fatalf("expected ErrNilEvaler for nil evaler, got allowed=%v err=%v", allowed, err)
	}
	if err := ReleaseFixedWindow(ctx, nil, "k"); !errors.Is(err, ErrNilEvaler) {
		t.Fatalf("expected ErrNilEvaler on release, got %v", err)
	}

	ev := newStubFixedWindowEvaler()
	for i := 1; i <= 2; i++ {
		allowed, err := AcquireFixedWindow(ctx, ev, "k1", 2, 60)
		if err != nil || !allowed {
			t.Fatalf("attempt %d expected allowed, got allowed=%v err=%v", i, allowed, err)
		}
	}
	if allowed, err := AcquireFixedWindow(ctx, ev, "k1", 2, 60); err != nil || allowed {
		t.Fatalf("attempt 3 expected rejected, got allowed=%v err=%v", allowed, err)
	}

	// 归还 1 次配额后可再次放行 1 次
	if err := ReleaseFixedWindow(ctx, ev, "k1"); err != nil {
		t.Fatalf("release failed: %v", err)
	}
	if allowed, err := AcquireFixedWindow(ctx, ev, "k1", 2, 60); err != nil || !allowed {
		t.Fatalf("expected allowed after release, got allowed=%v err=%v", allowed, err)
	}

	// Redis 报错直接透传错误
	ev.failNext = errors.New("redis down")
	if allowed, err := AcquireFixedWindow(ctx, ev, "k1", 2, 60); allowed || err == nil {
		t.Fatalf("expected error on redis failure, got allowed=%v err=%v", allowed, err)
	}
}
