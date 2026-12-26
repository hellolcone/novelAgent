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

// DeleteCharacterHandler 处理删除人物卡请求：DELETE /api/characters/:id
func DeleteCharacterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CharacterIdReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := character.NewDeleteCharacterLogic(r.Context(), svcCtx).DeleteCharacter(&req)
		response.Handle(w, r, resp, err)
	}
}
