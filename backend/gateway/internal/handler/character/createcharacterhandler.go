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

// CreateCharacterHandler 处理新建人物卡请求：POST /api/novels/:novel_id/characters
func CreateCharacterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateCharacterReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}
		resp, err := character.NewCreateCharacterLogic(r.Context(), svcCtx).CreateCharacter(&req)
		response.Handle(w, r, resp, err)
	}
}
