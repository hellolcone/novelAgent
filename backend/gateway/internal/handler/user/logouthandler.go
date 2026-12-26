package user

import (
	"net/http"

	"novelagent/common/response"
	"novelagent/gateway/internal/authcookie"
	"novelagent/gateway/internal/logic/user"
	"novelagent/gateway/internal/svc"
)

// LogoutHandler 处理退出登录请求（幂等吊销当前会话、清除 HttpOnly Cookie 并广播 L1 失效）：POST /api/auth/logout
func LogoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sessionToken, _ := authcookie.ExtractToken(r)
		resp, err := user.NewLogoutLogic(r.Context(), svcCtx).Logout(sessionToken)
		authcookie.ClearSessionCookie(w, svcCtx.CookieSecure(r))
		response.Handle(w, r, resp, err)
	}
}
