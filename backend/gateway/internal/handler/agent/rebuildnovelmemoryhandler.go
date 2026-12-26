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

// RebuildNovelMemoryHandler 处理覆盖小说向量绑定并异步重建记忆向量请求：POST /api/novels/:novel_id/memory/rebuild
func RebuildNovelMemoryHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.RebuildNovelMemoryReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewRebuildNovelMemoryLogic(r.Context(), svcCtx).RebuildNovelMemory(&req)
		response.Handle(w, r, resp, err)
	}
}
