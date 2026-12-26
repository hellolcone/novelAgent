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

// ListEntitiesHandler 处理查询结构化记忆实体列表请求：GET /api/novels/:novel_id/memory/entities
func ListEntitiesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListEntitiesReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewListEntitiesLogic(r.Context(), svcCtx).ListEntities(&req)
		response.Handle(w, r, resp, err)
	}
}
