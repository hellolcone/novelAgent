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

// CreatePipelinePresetHandler 处理新建自定义管道方案请求：POST /api/pipelines/presets
func CreatePipelinePresetHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreatePipelinePresetReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewCreatePipelinePresetLogic(r.Context(), svcCtx).CreatePipelinePreset(&req)
		response.Handle(w, r, resp, err)
	}
}
