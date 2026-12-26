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

// RegisterHandler 处理邮箱注册请求：POST /api/auth/register
func RegisterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.RegisterReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		ctx := ctxdata.WithClientIP(r.Context(), svcCtx.ClientIP.Extract(r))
		resp, err := user.NewRegisterLogic(ctx, svcCtx).Register(&req)
		if err == nil && resp != nil && resp.Session.Token != "" {
			authcookie.SetSessionCookie(w, resp.Session.Token, resp.Session.MaxExpiresAt, svcCtx.CookieSecure(r))
		}
		response.Handle(w, r, resp, err)
	}
}
