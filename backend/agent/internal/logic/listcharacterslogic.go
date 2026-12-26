package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// ListCharactersLogic 处理查询小说全部人物卡 RPC 请求。
type ListCharactersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListCharactersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListCharactersLogic {
	return &ListCharactersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListCharacters 校验小说归属权后按创建顺序返回人物卡列表。
func (l *ListCharactersLogic) ListCharacters(in *pb.ListCharactersReq) (*pb.ListCharactersResp, error) {
	if _, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId); err != nil {
		return nil, err
	}

	rows, err := l.svcCtx.Repo.Character.ListByNovel(l.ctx, in.NovelId, 0)
	if err != nil {
		return nil, err
	}

	out := make([]*pb.Character, 0, len(rows))
	for _, row := range rows {
		out = append(out, characterToPB(row))
	}
	return &pb.ListCharactersResp{Characters: out}, nil
}
