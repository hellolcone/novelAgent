package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// DeleteCharacterLogic 处理删除人物卡 RPC 请求。
type DeleteCharacterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteCharacterLogic {
	return &DeleteCharacterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteCharacter 单条 SQL 校验归属权并原子删除指定人物卡。
func (l *DeleteCharacterLogic) DeleteCharacter(in *pb.CharacterIdReq) (*pb.EmptyResp, error) {
	if err := l.svcCtx.Repo.Character.DeleteOwned(l.ctx, in.UserId, in.Id); err != nil {
		return nil, err
	}
	return &pb.EmptyResp{}, nil
}
