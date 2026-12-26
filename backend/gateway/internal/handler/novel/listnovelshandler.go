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

// ListNovelsHandler 处理分页获取小说列表请求：GET /api/novels/?page=1&page_size=20
func ListNovelsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListNovelsReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := novel.NewListNovelsLogic(r.Context(), svcCtx).ListNovels(&req)
		response.Handle(w, r, resp, err)
	}
}
