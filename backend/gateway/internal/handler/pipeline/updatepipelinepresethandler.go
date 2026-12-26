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

// UpdatePipelinePresetHandler 处理更新或覆写管道方案请求：PUT /api/pipelines/presets/:id
func UpdatePipelinePresetHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdatePipelinePresetReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewUpdatePipelinePresetLogic(r.Context(), svcCtx).UpdatePipelinePreset(&req)
		response.Handle(w, r, resp, err)
	}
}
