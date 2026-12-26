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

// UpdateNovelHandler 处理更新小说信息请求：PUT /api/novels/:id
func UpdateNovelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateNovelReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := novel.NewUpdateNovelLogic(r.Context(), svcCtx).UpdateNovel(&req)
		response.Handle(w, r, resp, err)
	}
}
