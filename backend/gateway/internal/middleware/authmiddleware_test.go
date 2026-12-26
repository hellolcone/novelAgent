package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"novelagent/common/token"
	"novelagent/gateway/internal/authcookie"
)

func TestExtractToken_CookieAndBearer(t *testing.T) {
	// 1. Cookie 优先于 Bearer
	req := httptest.NewRequest(http.MethodGet, "/api/user/me", nil)
	req.AddCookie(&http.Cookie{Name: authcookie.CookieName, Value: "sid_from_cookie"})
	req.Header.Set("Authorization", "Bearer sid_from_header")
	got, ok := authcookie.ExtractToken(req)
	if !ok || got != "sid_from_cookie" {
		t.Fatalf("期望优先读取 Cookie，实际=(%q, %v)", got, ok)
	}

	// 2. 无 Cookie 时回退 Bearer
	tests := []struct {
		header string
		want   string
		ok     bool
	}{
		{"Bearer sid_abc123", "sid_abc123", true},
		{"bearer sid_abc123", "sid_abc123", true},
		{"  BEARER   sid_abc123  ", "sid_abc123", true},
		{"sid_abc123", "", false},
		{"Basic dXNlcjpwYXNz", "", false},
		{"Bearer ", "", false},
		{"", "", false},
	}

	for _, tc := range tests {
		r := httptest.NewRequest(http.MethodGet, "/api/user/me", nil)
		if tc.header != "" {
			r.Header.Set("Authorization", tc.header)
		}
		got, ok := authcookie.ExtractToken(r)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ExtractToken(header=%q) = (%q, %v), want (%q, %v)", tc.header, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCSRFMiddleware(t *testing.T) {
	mw := NewCSRFMiddleware().Handle(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. 安全读方法（GET / OPTIONS / HEAD）无需自定义头直接放行
	for _, method := range []string{http.MethodGet, http.MethodOptions, http.MethodHead} {
		req := httptest.NewRequest(method, "/api/novels", nil)
		req.AddCookie(&http.Cookie{Name: authcookie.CookieName, Value: "sid_123"})
		rec := httptest.NewRecorder()
		mw(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s request should pass without CSRF header, got %d", method, rec.Code)
		}
	}

	// 2. 携带 Cookie 的写请求（POST / PUT / DELETE）缺少 X-Requested-With 必须拦截为 403
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(method, "/api/auth/logout", nil)
		req.AddCookie(&http.Cookie{Name: authcookie.CookieName, Value: "sid_123"})
		rec := httptest.NewRecorder()
		mw(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s cookie request without CSRF header should return 403, got %d", method, rec.Code)
		}
	}

	// 3. 登录/注册等无 Bearer 的写请求缺少 X-Requested-With 同样拦截（防 Login CSRF）
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	loginRec := httptest.NewRecorder()
	mw(loginRec, loginReq)
	if loginRec.Code != http.StatusForbidden {
		t.Fatalf("POST /api/auth/login without CSRF header should return 403, got %d", loginRec.Code)
	}

	// 4. 携带 X-Requested-With: XMLHttpRequest 的写请求正常放行
	validReq := httptest.NewRequest(http.MethodPost, "/api/novels/1/agent/run", nil)
	validReq.AddCookie(&http.Cookie{Name: authcookie.CookieName, Value: "sid_123"})
	validReq.Header.Set(CSRFHeaderName, CSRFHeaderValue)
	validRec := httptest.NewRecorder()
	mw(validRec, validReq)
	if validRec.Code != http.StatusOK {
		t.Fatalf("POST with valid X-Requested-With should pass, got %d", validRec.Code)
	}

	// 5. 纯 Bearer API/CLI 请求（无 Cookie）豁免放行；但若同时携带了浏览器 Cookie 仍需校验自定义头
	bearerReq := httptest.NewRequest(http.MethodPost, "/api/novels", nil)
	bearerReq.Header.Set("Authorization", "Bearer sid_cli_token")
	bearerRec := httptest.NewRecorder()
	mw(bearerRec, bearerReq)
	if bearerRec.Code != http.StatusOK {
		t.Fatalf("pure Bearer request without cookie should pass, got %d", bearerRec.Code)
	}

	mixedReq := httptest.NewRequest(http.MethodPost, "/api/novels", nil)
	mixedReq.AddCookie(&http.Cookie{Name: authcookie.CookieName, Value: "sid_cookie"})
	mixedReq.Header.Set("Authorization", "Bearer sid_cli_token")
	mixedRec := httptest.NewRecorder()
	mw(mixedRec, mixedReq)
	if mixedRec.Code != http.StatusForbidden {
		t.Fatalf("request carrying session cookie without CSRF header must return 403, got %d", mixedRec.Code)
	}
}

func TestAuthMiddleware_RejectsMalformedTokenBeforeRPC(t *testing.T) {
	// 注入 nil UserRpc：若畸形 Token 未被前置格式检查拦住而尝试穿透回源，会直接触发 nil panic
	mw := NewAuthMiddleware(nil, nil).Handle(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	validTok, err := token.New("sid_")
	if err != nil || !token.IsValid(validTok, "sid_") {
		t.Fatalf("token.New(\"sid_\") should pass token.IsValid, tok=%q err=%v", validTok, err)
	}

	malformed := []string{
		"123456",
		"sid_too_short",
		"at_" + strings.Repeat("a", 64),
		"sid_" + strings.Repeat("A", 64), // 大写十六进制非法
		"sid_" + strings.Repeat("g", 64), // 非十六进制字符
		"sid_" + strings.Repeat("a", 63),
		"sid_" + strings.Repeat("a", 65),
	}
	for _, bad := range malformed {
		req := httptest.NewRequest(http.MethodGet, "/api/user/me", nil)
		req.Header.Set("Authorization", "Bearer "+bad)
		rec := httptest.NewRecorder()
		mw(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("malformed token %q should be rejected with 401 before RPC, got %d", bad, rec.Code)
		}
	}
}
