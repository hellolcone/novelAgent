package character

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeleteCharacterLogic 负责删除指定人物卡。
type DeleteCharacterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewDeleteCharacterLogic 创建删除人物卡逻辑实例。
func NewDeleteCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteCharacterLogic {
	return &DeleteCharacterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// DeleteCharacter 调用 agent.rpc 删除指定人物卡。
func (l *DeleteCharacterLogic) DeleteCharacter(req *types.CharacterIdReq) (*types.EmptyResp, error) {
	_, err := l.svcCtx.AgentRpc.DeleteCharacter(l.ctx, &pb.CharacterIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	return &types.EmptyResp{}, nil
}
