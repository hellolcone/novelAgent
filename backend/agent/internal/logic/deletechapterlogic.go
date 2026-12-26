package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// DeleteChapterLogic 处理删除章节 RPC 请求。
type DeleteChapterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChapterLogic {
	return &DeleteChapterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeleteChapter 在事务内校验归属权后删除章节，并同步清理该章节在 memory_chunks 中的长期记忆切片。
func (l *DeleteChapterLogic) DeleteChapter(in *pb.ChapterIdReq) (*pb.EmptyResp, error) {
	if in.UserId <= 0 || in.Id <= 0 {
		return nil, errx.ErrInvalidParam
	}

	if err := l.svcCtx.Repo.Chapter.DeleteOwned(l.ctx, in.UserId, in.Id); err != nil {
		return nil, err
	}
	if l.svcCtx.MemorySync != nil {
		l.svcCtx.MemorySync.Cancel(in.Id)
	}
	return &pb.EmptyResp{}, nil
}
