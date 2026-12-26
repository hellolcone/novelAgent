package middleware

import (
	"net/http"
	"strings"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/authcookie"
)

const (
	// CSRFHeaderName 为写操作防跨站/跨子域请求伪造要求的自定义请求头名称。
	// HTML <form> 表单无法附加自定义头；跨源脚本附加该头会触发浏览器 CORS 预检并被网关默认拒绝。
	CSRFHeaderName  = "X-Requested-With"
	CSRFHeaderValue = "XMLHttpRequest"
)

// CSRFMiddleware 对所有状态变更请求（POST / PUT / DELETE / PATCH）执行自定义头二次校验，
// 封堵同主域兄弟子域名绕过 SameSite=Lax 发起的跨站请求伪造（含登录/登出 CSRF）。
type CSRFMiddleware struct{}

// NewCSRFMiddleware 创建网关全局 CSRF 防护中间件。
func NewCSRFMiddleware() *CSRFMiddleware {
	return &CSRFMiddleware{}
}

// Handle 校验非安全 HTTP 方法是否携带合法的 X-Requested-With 头；
// 仅对“未携带会话 Cookie 且显式使用 Authorization: Bearer”的纯 API/CLI 调用豁免。
func (m *CSRFMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next(w, r)
			return
		}

		// 纯 Bearer 调用（未携带浏览器环境 Cookie）天然不存在浏览器自动附带凭据的 CSRF 风险
		if !authcookie.HasSessionCookie(r) {
			if _, hasBearer := authcookie.ExtractBearerToken(r.Header.Get("Authorization")); hasBearer {
				next(w, r)
				return
			}
		}

		if !strings.EqualFold(strings.TrimSpace(r.Header.Get(CSRFHeaderName)), CSRFHeaderValue) {
			response.Handle(w, r, nil, errx.ErrCSRFRejected)
			return
		}

		next(w, r)
	}
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
