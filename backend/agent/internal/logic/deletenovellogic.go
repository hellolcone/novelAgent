package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// DeleteNovelLogic 处理删除小说 RPC 请求（外键 ON DELETE CASCADE 自动级联清理子数据）。
type DeleteNovelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteNovelLogic {
	return &DeleteNovelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteNovel 删除当前用户拥有的指定小说；不存在或不属于当前用户时返回 ErrNotFound。
func (l *DeleteNovelLogic) DeleteNovel(in *pb.NovelIdReq) (*pb.EmptyResp, error) {
	if in.UserId <= 0 || in.Id <= 0 {
		return nil, errx.ErrInvalidParam
	}

	if err := l.svcCtx.Repo.Novel.DeleteOwnedCascade(l.ctx, in.UserId, in.Id); err != nil {
		return nil, err
	}
	return &pb.EmptyResp{}, nil
}
