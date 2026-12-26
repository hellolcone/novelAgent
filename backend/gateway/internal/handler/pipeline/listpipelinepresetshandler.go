package pipeline

import (
	"net/http"

	"novelagent/common/response"
	"novelagent/gateway/internal/logic/pipeline"
	"novelagent/gateway/internal/svc"
)

// ListPipelinePresetsHandler 处理获取管道方案列表请求：GET /api/pipelines/presets
func ListPipelinePresetsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := pipeline.NewListPipelinePresetsLogic(r.Context(), svcCtx).ListPipelinePresets()
		response.Handle(w, r, resp, err)
	}
}
