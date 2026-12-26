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

// UpdateCharacterHandler 处理更新人物卡请求：PUT /api/characters/:id
func UpdateCharacterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateCharacterReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := character.NewUpdateCharacterLogic(r.Context(), svcCtx).UpdateCharacter(&req)
		response.Handle(w, r, resp, err)
	}
}
