package chapter

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/chapter"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListChaptersHandler 处理获取小说章节目录请求：GET /api/novels/:novel_id/chapters
func ListChaptersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListChaptersReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := chapter.NewListChaptersLogic(r.Context(), svcCtx).ListChapters(&req)
		response.Handle(w, r, resp, err)
	}
}
