package user

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/ctxdata"
	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/authcookie"
	"novelagent/gateway/internal/logic/user"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// LoginHandler 处理邮箱密码登录请求：POST /api/auth/login
func LoginHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.LoginReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		ctx := ctxdata.WithClientIP(r.Context(), svcCtx.ClientIP.Extract(r))
		resp, err := user.NewLoginLogic(ctx, svcCtx).Login(&req)
		if err == nil && resp != nil && resp.Session.Token != "" {
			authcookie.SetSessionCookie(w, resp.Session.Token, resp.Session.MaxExpiresAt, svcCtx.CookieSecure(r))
		}
		response.Handle(w, r, resp, err)
	}
}
