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

// UpsertLLMConfigHandler 处理保存/更新当前用户 LLM 配置请求：PUT /api/settings/llm
func UpsertLLMConfigHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpsertLLMConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewUpsertLLMConfigLogic(r.Context(), svcCtx).UpsertLLMConfig(&req)
		response.Handle(w, r, resp, err)
	}
}
