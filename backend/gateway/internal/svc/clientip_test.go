package svc

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/service"

	"novelagent/gateway/internal/config"
)

func TestClientIPExtractor_DirectIgnoresSpoofedXFF(t *testing.T) {
	ex, err := NewClientIPExtractor(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "203.0.113.50:54321"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	req.Header.Set("X-Real-IP", "9.9.9.9")

	if got := ex.Extract(req); got != "203.0.113.50" {
		t.Fatalf("expected direct remote addr 203.0.113.50, got %q", got)
	}
}

func TestClientIPExtractor_TrustedProxyRightToLeft(t *testing.T) {
	ex, err := NewClientIPExtractor([]string{"127.0.0.1/32", "10.0.0.0/8"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 客户端在最左侧伪造 8.8.8.8，经两级内网代理后到达网关：应从右往左取第一个非可信 IP (198.51.100.7)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:41234"
	req.Header.Set("X-Forwarded-For", "8.8.8.8, 198.51.100.7, 10.1.2.3")

	if got := ex.Extract(req); got != "198.51.100.7" {
		t.Fatalf("expected 198.51.100.7, got %q", got)
	}

	// 不可信公网直连即使伪造了 XFF，也绝不能信任 XFF
	directReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	directReq.RemoteAddr = "198.51.100.99:12345"
	directReq.Header.Set("X-Forwarded-For", "1.1.1.1")
	if got := ex.Extract(directReq); got != "198.51.100.99" {
		t.Fatalf("expected 198.51.100.99, got %q", got)
	}
}

func TestClientIPExtractor_XRealIPFallbackAndIPv6(t *testing.T) {
	ex, err := NewClientIPExtractor([]string{"::1", "127.0.0.1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", nil)
	req.RemoteAddr = "[::1]:55555"
	req.Header.Set("X-Real-IP", "2001:db8::1")

	if got := ex.Extract(req); got != "2001:db8::1" {
		t.Fatalf("expected 2001:db8::1, got %q", got)
	}
}

func TestClientIPExtractor_InvalidCIDR(t *testing.T) {
	if _, err := NewClientIPExtractor([]string{"not-an-ip"}); err == nil {
		t.Fatal("expected error for invalid trusted proxy entry")
	}
}

func TestClientIPExtractor_MultiHeaderXFFAndMalformedNoFallback(t *testing.T) {
	ex, err := NewClientIPExtractor([]string{"127.0.0.1/32", "10.0.0.0/8"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 客户端伪造第 1 行 XFF，代理追加第 2 行真实 IP：必须从后往前读到 203.0.113.9
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:40001"
	req.Header.Add("X-Forwarded-For", "1.2.3.4")
	req.Header.Add("X-Forwarded-For", "203.0.113.9, 10.0.0.5")
	if got := ex.Extract(req); got != "203.0.113.9" {
		t.Fatalf("expected 203.0.113.9 from second XFF header, got %q", got)
	}

	// 携带畸形 XFF 时不再降级信任 X-Real-IP，直接回退 peerAddr
	badReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	badReq.RemoteAddr = "127.0.0.1:40002"
	badReq.Header.Set("X-Forwarded-For", "not-a-valid-ip")
	badReq.Header.Set("X-Real-IP", "9.9.9.9")
	if got := ex.Extract(badReq); got != "127.0.0.1" {
		t.Fatalf("expected fallback to peer 127.0.0.1 on malformed XFF, got %q", got)
	}
}

func TestServiceContext_CookieSecure(t *testing.T) {
	ex := MustNewClientIPExtractor([]string{"127.0.0.1/32"})

	// 1. 生产模式（Mode=pro）：即便 CookieSecure=false 且为明文 HTTP，也必须强制 Secure=true
	var proCfg config.Config
	proCfg.Mode = service.ProMode
	proSvc := &ServiceContext{
		Config:   proCfg,
		ClientIP: ex,
	}
	proReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	proReq.RemoteAddr = "203.0.113.10:12345"
	if !proSvc.CookieSecure(proReq) {
		t.Fatal("expected CookieSecure=true in pro mode even when config CookieSecure is false")
	}

	// 2. 开发模式（Mode=dev）：不可信公网直连伪造 X-Forwarded-Proto: https 必须被忽略（返回 false）
	var devCfg config.Config
	devCfg.Mode = service.DevMode
	devSvc := &ServiceContext{
		Config:   devCfg,
		ClientIP: ex,
	}
	spoofReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	spoofReq.RemoteAddr = "203.0.113.10:12345"
	spoofReq.Header.Set("X-Forwarded-Proto", "https")
	if devSvc.CookieSecure(spoofReq) {
		t.Fatal("expected spoofed X-Forwarded-Proto from untrusted peer to be ignored")
	}

	// 3. 可信反向代理转发 X-Forwarded-Proto: https：应识别为 Secure=true
	proxyReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	proxyReq.RemoteAddr = "127.0.0.1:45678"
	proxyReq.Header.Set("X-Forwarded-Proto", "https, http")
	if !devSvc.CookieSecure(proxyReq) {
		t.Fatal("expected trusted proxy X-Forwarded-Proto=https to yield Secure=true")
	}

	// 4. 直连 TLS：无论何种模式均返回 true
	tlsReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	tlsReq.RemoteAddr = "203.0.113.10:12345"
	tlsReq.TLS = &tls.ConnectionState{}
	if !devSvc.CookieSecure(tlsReq) {
		t.Fatal("expected direct TLS request to yield Secure=true")
	}
}

func TestValidateAuthCacheConf_ProRequiresRedisAddr(t *testing.T) {
	// 开发模式允许为空（仅打告警日志，不 panic）
	ValidateAuthCacheConf(service.DevMode, config.AuthCacheConf{})
	// 生产模式配置非空时通过
	ValidateAuthCacheConf(service.ProMode, config.AuthCacheConf{RedisAddr: "127.0.0.1:6379"})

	// 生产模式漏配 RedisAddr 时必须启动期直接 panic 阻止静默带病上线
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when Mode=pro and AuthCache.RedisAddr is empty")
		}
	}()
	ValidateAuthCacheConf(service.ProMode, config.AuthCacheConf{RedisAddr: "   "})
}

func TestServiceContext_SSEDrain(t *testing.T) {
	// 1. 单机默认 SSEDrainSeconds=0：BeginSSEDrain 应立即关闭通知通道，且重复调用与 Close 幂等安全
	s0 := &ServiceContext{
		Config:     config.Config{SSEDrainSeconds: 0},
		sseDrainCh: make(chan struct{}),
	}
	s0.BeginSSEDrain()
	select {
	case <-s0.SSEShutdownCh():
	default:
		t.Fatal("expected SSEShutdownCh closed immediately when SSEDrainSeconds=0")
	}
	s0.BeginSSEDrain()
	s0.Close()

	// 2. 多机模式 SSEDrainSeconds > 0：BeginSSEDrain 不会立即关闭通道；Close 可提前安全清理定时器
	sMulti := &ServiceContext{
		Config:     config.Config{SSEDrainSeconds: 60},
		sseDrainCh: make(chan struct{}),
	}
	sMulti.BeginSSEDrain()
	select {
	case <-sMulti.SSEShutdownCh():
		t.Fatal("expected SSEShutdownCh to stay open during drain grace window")
	case <-time.After(20 * time.Millisecond):
	}
	sMulti.Close()
	select {
	case <-sMulti.SSEShutdownCh():
	default:
		t.Fatal("expected Close() to close SSEShutdownCh")
	}
}
