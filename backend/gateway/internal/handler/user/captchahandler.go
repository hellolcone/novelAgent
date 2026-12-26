package user

import (
	"net/http"

	"novelagent/common/ctxdata"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/user"
	"novelagent/gateway/internal/svc"
)

// CaptchaHandler 处理获取图形算术验证码请求：GET /api/auth/captcha
func CaptchaHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := ctxdata.WithClientIP(r.Context(), svcCtx.ClientIP.Extract(r))
		resp, err := user.NewCaptchaLogic(ctx, svcCtx).Captcha()
		w.Header().Set("Cache-Control", "no-store")
		response.Handle(w, r, resp, err)
	}
}
