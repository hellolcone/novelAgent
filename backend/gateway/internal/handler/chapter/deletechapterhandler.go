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

// DeleteChapterHandler 处理删除章节请求：DELETE /api/chapters/:id
func DeleteChapterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ChapterIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := chapter.NewDeleteChapterLogic(r.Context(), svcCtx).DeleteChapter(&req)
		response.Handle(w, r, resp, err)
	}
}
