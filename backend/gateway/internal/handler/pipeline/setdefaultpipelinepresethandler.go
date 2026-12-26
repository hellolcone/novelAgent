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

// SetDefaultPipelinePresetHandler 处理设置默认管道方案请求：PUT /api/pipelines/presets/:id/default
func SetDefaultPipelinePresetHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.PipelinePresetIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewSetDefaultPipelinePresetLogic(r.Context(), svcCtx).SetDefaultPipelinePreset(&req)
		response.Handle(w, r, resp, err)
	}
}
