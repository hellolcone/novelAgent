package user

import (
	"net/http"

	"novelagent/common/response"
	"novelagent/gateway/internal/logic/user"
	"novelagent/gateway/internal/svc"
)

// MeHandler 处理获取当前登录用户信息请求：GET /api/user/me
func MeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := user.NewMeLogic(r.Context(), svcCtx).Me()
		response.Handle(w, r, resp, err)
	}
}
