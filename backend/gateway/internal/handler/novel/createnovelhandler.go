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

// CreateNovelHandler 处理新建小说请求：POST /api/novels/
func CreateNovelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.NovelBody
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := novel.NewCreateNovelLogic(r.Context(), svcCtx).CreateNovel(&req)
		response.Handle(w, r, resp, err)
	}
}
