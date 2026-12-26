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

// AssistNovelSettingHandler 处理 AI 润色扩写/构思小说设定请求：POST /api/agent/assist-setting
func AssistNovelSettingHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AssistNovelSettingReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := agent.NewAssistNovelSettingLogic(r.Context(), svcCtx).AssistNovelSetting(&req)
		response.Handle(w, r, resp, err)
	}
}
