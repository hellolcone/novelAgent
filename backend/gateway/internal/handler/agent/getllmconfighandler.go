package agent

import (
	"net/http"

	"novelagent/common/response"
	"novelagent/gateway/internal/logic/agent"
	"novelagent/gateway/internal/svc"
)

// GetLLMConfigHandler 处理获取当前用户 LLM 配置请求：GET /api/settings/llm
func GetLLMConfigHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := agent.NewGetLLMConfigLogic(r.Context(), svcCtx).GetLLMConfig()
		response.Handle(w, r, resp, err)
	}
}
