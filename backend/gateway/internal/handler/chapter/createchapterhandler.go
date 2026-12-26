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

// CreateChapterHandler 处理新建章节请求：POST /api/novels/:novel_id/chapters
func CreateChapterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateChapterReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := chapter.NewCreateChapterLogic(r.Context(), svcCtx).CreateChapter(&req)
		response.Handle(w, r, resp, err)
	}
}
