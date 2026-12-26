package pipeline

import (
	"net/http"

	"novelagent/common/response"
	"novelagent/gateway/internal/logic/pipeline"
	"novelagent/gateway/internal/svc"
)

// ListPipelineNodesHandler 处理获取创作管道节点列表请求：GET /api/pipelines/nodes
func ListPipelineNodesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := pipeline.NewListPipelineNodesLogic(r.Context(), svcCtx).ListPipelineNodes()
		response.Handle(w, r, resp, err)
	}
}
