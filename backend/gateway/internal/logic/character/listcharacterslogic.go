package character

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListCharactersLogic 负责查询指定小说下的全部人物卡列表。
type ListCharactersLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewListCharactersLogic 创建人物列表查询逻辑实例。
func NewListCharactersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCharactersLogic {
	return &ListCharactersLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// ListCharacters 调用 agent.rpc 获取人物卡列表，空列表保证返回 []。
func (l *ListCharactersLogic) ListCharacters(req *types.ListCharactersReq) (*types.ListCharactersResp, error) {
	r, err := l.svcCtx.AgentRpc.ListCharacters(l.ctx, &pb.ListCharactersReq{
		UserId:  ctxdata.UserID(l.ctx),
		NovelId: req.NovelId,
	})
	if err != nil {
		return nil, err
	}
	characters := make([]types.Character, 0, len(r.Characters))
	for _, c := range r.Characters {
		characters = append(characters, characterFromPB(c))
	}
	return &types.ListCharactersResp{Characters: characters}, nil
}
