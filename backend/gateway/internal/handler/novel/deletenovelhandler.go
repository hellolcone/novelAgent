package novel

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/novel"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeleteNovelHandler 处理删除小说请求：DELETE /api/novels/:id
func DeleteNovelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.NovelIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := novel.NewDeleteNovelLogic(r.Context(), svcCtx).DeleteNovel(&req)
		response.Handle(w, r, resp, err)
	}
}
