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

// SearchMemoryHandler 处理语义记忆向量检索请求：POST /api/novels/:novel_id/memory/search
func SearchMemoryHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SearchMemoryReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewSearchMemoryLogic(r.Context(), svcCtx).SearchMemory(&req)
		response.Handle(w, r, resp, err)
	}
}
