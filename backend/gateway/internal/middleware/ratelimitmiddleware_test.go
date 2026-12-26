package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"novelagent/common/redisx"
)

type fakeRateLimitEvaler struct {
	mu     sync.Mutex
	counts map[string]int64
	err    error
}

func newFakeRateLimitEvaler() *fakeRateLimitEvaler {
	return &fakeRateLimitEvaler{counts: make(map[string]int64)}
}

func (f *fakeRateLimitEvaler) EvalCtx(_ context.Context, script string, keys []string, args ...any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if script != redisx.LuaAcquireFixedWindow {
		return nil, errors.New("unexpected lua script")
	}
	key := keys[0]
	limit := int64(args[0].(int))
	if f.counts[key] >= limit {
		return int64(0), nil
	}
	f.counts[key]++
	return int64(1), nil
}

func TestPublicRateLimitMiddleware_RouteIsolationAndOverride(t *testing.T) {
	ev := newFakeRateLimitEvaler()
	mw := NewPublicRateLimitMiddleware(
		ev,
		func(r *http.Request) string { return r.RemoteAddr },
		RateLimitRule{Limit: 2, WindowSeconds: 60},
		map[string]RateLimitRule{
			"POST /api/auth/login": {Limit: 1, WindowSeconds: 120},
		},
	)

	okHandler := mw.Handle(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	doReq := func(method, target, ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		okHandler(rec, req)
		return rec
	}

	// 1. 覆写路由 POST /api/auth/login（limit=1, window=120）
	if rec := doReq(http.MethodPost, "/api/auth/login", "203.0.113.10"); rec.Code != http.StatusOK {
		t.Fatalf("first login attempt expected 200, got %d", rec.Code)
	}
	rec := doReq(http.MethodPost, "/api/auth/login", "203.0.113.10")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "120" {
		t.Fatalf("second login attempt expected 429 with Retry-After=120, got code=%d retry-after=%q", rec.Code, rec.Header().Get("Retry-After"))
	}

	// 2. 同 IP 访问其他公开接口 POST /api/auth/logout 独立计数，不受 login 限流影响（走默认 limit=2）
	if rec := doReq(http.MethodPost, "/api/auth/logout", "203.0.113.10"); rec.Code != http.StatusOK {
		t.Fatalf("first logout expected 200, got %d", rec.Code)
	}
	if rec := doReq(http.MethodPost, "/api/auth/logout", "203.0.113.10"); rec.Code != http.StatusOK {
		t.Fatalf("second logout expected 200, got %d", rec.Code)
	}
	if rec := doReq(http.MethodPost, "/api/auth/logout", "203.0.113.10"); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("third logout expected 429 with Retry-After=60, got code=%d retry-after=%q", rec.Code, rec.Header().Get("Retry-After"))
	}

	// 3. 不同 IP 互不影响
	if rec := doReq(http.MethodPost, "/api/auth/login", "203.0.113.11"); rec.Code != http.StatusOK {
		t.Fatalf("other IP login expected 200, got %d", rec.Code)
	}
}

func TestPublicRateLimitMiddleware_PathParamNormalizationAndForRoute(t *testing.T) {
	ev := newFakeRateLimitEvaler()
	mw := NewPublicRateLimitMiddleware(
		ev,
		func(r *http.Request) string { return "198.51.100.7" },
		RateLimitRule{Limit: 2, WindowSeconds: 60},
		nil,
	)

	// 1. 默认 Handle 自动把纯数字路径段归一化为 :id，防止换 /1 /2 /3 绕过限流
	numericHandler := mw.Handle(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for i, target := range []string{"/api/public/share/101", "/api/public/share/202", "/api/public/share/303"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		numericHandler(rec, req)
		want := http.StatusOK
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("request %d (%s): got %d, want %d", i+1, target, rec.Code, want)
		}
	}

	// 2. ForRoute 为带非数字 slug 的路径显式绑定统一 routeKey
	slugHandler := mw.ForRoute("GET /api/public/article/:slug")(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for i, target := range []string{"/api/public/article/alpha", "/api/public/article/beta", "/api/public/article/gamma"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		slugHandler(rec, req)
		want := http.StatusOK
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("slug request %d (%s): got %d, want %d", i+1, target, rec.Code, want)
		}
	}

	// 验证只生成了 2 个桶（而非 6 个高基数 key）
	ev.mu.Lock()
	keyCount := len(ev.counts)
	ev.mu.Unlock()
	if keyCount != 2 {
		t.Fatalf("expected exactly 2 normalized redis keys, got %d", keyCount)
	}
}

func TestPublicRateLimitMiddleware_FailClosedOnRedisError(t *testing.T) {
	// 1. Redis 报错直接返 503 拦截
	ev := newFakeRateLimitEvaler()
	ev.err = errors.New("connection refused")
	mw := NewPublicRateLimitMiddleware(
		ev,
		func(r *http.Request) string { return "198.51.100.8" },
		RateLimitRule{Limit: 30, WindowSeconds: 60},
		nil,
	)
	called := false
	h := mw.Handle(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if rec.Code != http.StatusServiceUnavailable || called {
		t.Fatalf("expected 503 and handler skipped on redis error, got code=%d called=%v", rec.Code, called)
	}

	// 2. evaler == nil 同样直接返 503 拦截
	nilMW := NewPublicRateLimitMiddleware(nil, nil, RateLimitRule{Limit: 30, WindowSeconds: 60}, nil)
	rec2 := httptest.NewRecorder()
	nilMW.Handle(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})(rec2, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	if rec2.Code != http.StatusServiceUnavailable || called {
		t.Fatalf("expected 503 and handler skipped when evaler is nil, got code=%d called=%v", rec2.Code, called)
	}
}
