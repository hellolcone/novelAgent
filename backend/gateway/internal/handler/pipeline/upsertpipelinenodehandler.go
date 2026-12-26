package pipeline

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/pipeline"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpsertPipelineNodeHandler 处理新增或覆写管道节点配置请求：POST /api/pipelines/nodes
func UpsertPipelineNodeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpsertPipelineNodeReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewUpsertPipelineNodeLogic(r.Context(), svcCtx).UpsertPipelineNode(&req)
		response.Handle(w, r, resp, err)
	}
}
