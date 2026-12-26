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

// GetNovelHandler 处理获取单部小说详情请求：GET /api/novels/:id
func GetNovelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.NovelIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := novel.NewGetNovelLogic(r.Context(), svcCtx).GetNovel(&req)
		response.Handle(w, r, resp, err)
	}
}
