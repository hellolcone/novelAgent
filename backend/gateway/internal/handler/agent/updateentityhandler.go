package agent

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/agent"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdateEntityHandler 处理人工修正结构化记忆实体请求：PUT /api/novels/:novel_id/memory/entities/:id
func UpdateEntityHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateEntityReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewUpdateEntityLogic(r.Context(), svcCtx).UpdateEntity(&req)
		response.Handle(w, r, resp, err)
	}
}
