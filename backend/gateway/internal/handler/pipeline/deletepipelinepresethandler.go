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

// DeletePipelinePresetHandler 处理删除自定义管道方案请求：DELETE /api/pipelines/presets/:id
func DeletePipelinePresetHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.PipelinePresetIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewDeletePipelinePresetLogic(r.Context(), svcCtx).DeletePipelinePreset(&req)
		response.Handle(w, r, resp, err)
	}
}
