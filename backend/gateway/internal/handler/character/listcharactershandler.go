package character

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/character"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListCharactersHandler 处理获取小说人物列表请求：GET /api/novels/:novel_id/characters
func ListCharactersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListCharactersReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := character.NewListCharactersLogic(r.Context(), svcCtx).ListCharacters(&req)
		response.Handle(w, r, resp, err)
	}
}
