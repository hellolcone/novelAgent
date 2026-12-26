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

// GetChapterHandler 处理获取单章详情请求：GET /api/chapters/:id
func GetChapterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ChapterIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := chapter.NewGetChapterLogic(r.Context(), svcCtx).GetChapter(&req)
		response.Handle(w, r, resp, err)
	}
}
