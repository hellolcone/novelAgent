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

// DeletePipelineNodeHandler 处理删除自定义节点请求：DELETE /api/pipelines/nodes/:key
func DeletePipelineNodeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeletePipelineNodeReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := pipeline.NewDeletePipelineNodeLogic(r.Context(), svcCtx).DeletePipelineNode(&req)
		response.Handle(w, r, resp, err)
	}
}
