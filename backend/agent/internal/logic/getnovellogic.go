package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// GetNovelLogic 处理查询单部小说详情 RPC 请求。
type GetNovelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetNovelLogic {
	return &GetNovelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetNovel 校验归属权并返回小说详情。
func (l *GetNovelLogic) GetNovel(in *pb.NovelIdReq) (*pb.NovelResp, error) {
	novel, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.Id)
	if err != nil {
		return nil, err
	}
	return &pb.NovelResp{Novel: novelToPB(novel)}, nil
}
