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

// UpdateChapterHandler 处理保存/更新章节请求：PUT /api/chapters/:id
func UpdateChapterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateChapterReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := chapter.NewUpdateChapterLogic(r.Context(), svcCtx).UpdateChapter(&req)
		response.Handle(w, r, resp, err)
	}
}
