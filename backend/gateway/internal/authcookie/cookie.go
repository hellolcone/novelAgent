// Package authcookie 统一处理 Gateway 层的 HttpOnly Cookie 读写与 Bearer 双兼容提取。
package authcookie

import (
	"net/http"
	"strings"
	"time"
)

// CookieName 为 Web 端 HttpOnly 会话 Cookie 名称。
const CookieName = "na_sid"

// HasSessionCookie 判断请求是否携带了非空会话 Cookie（用于识别基于浏览器环境凭据的请求）。
func HasSessionCookie(r *http.Request) bool {
	if r == nil {
		return false
	}
	ck, err := r.Cookie(CookieName)
	return err == nil && strings.TrimSpace(ck.Value) != ""
}

// ExtractToken 按「优先 HttpOnly Cookie，其次 Authorization: Bearer」提取会话令牌。
func ExtractToken(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	if ck, err := r.Cookie(CookieName); err == nil {
		if v := strings.TrimSpace(ck.Value); v != "" {
			return v, true
		}
	}
	return ExtractBearerToken(r.Header.Get("Authorization"))
}

// ExtractBearerToken 解析请求头中的 Authorization: Bearer <token>（Bearer 前缀忽略大小写）。
func ExtractBearerToken(header string) (string, bool) {
	scheme, rest, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	tok := strings.TrimSpace(rest)
	if tok == "" {
		return "", false
	}
	return tok, true
}

// ResolveSecure 判定会话 Cookie 是否应启用 Secure 属性：
//  1. forceSecure 为 true（如生产环境 Mode=pro 或显式配置 CookieSecure=true）时强制返回 true；
//  2. 直连 TLS（r.TLS != nil）时返回 true；
//  3. 仅当直连对端命中 TrustedProxies 可信代理白名单时，才信任 X-Forwarded-Proto: https，防止客户端伪造请求头。
func ResolveSecure(r *http.Request, forceSecure, trustedProxy bool) bool {
	if forceSecure {
		return true
	}
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if !trustedProxy {
		return false
	}
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// SetSessionCookie 向浏览器种下 HttpOnly + SameSite=Lax 会话 Cookie。
func SetSessionCookie(w http.ResponseWriter, rawToken string, maxExpiresAt int64, secure bool) {
	if rawToken == "" {
		return
	}
	maxAge := int(maxExpiresAt - time.Now().Unix())
	if maxAge <= 0 {
		maxAge = 30 * 24 * 3600
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie 立即清除浏览器中的会话 Cookie。
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
