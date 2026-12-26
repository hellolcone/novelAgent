package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// GetChapterLogic 处理获取单章完整内容 RPC 请求。
type GetChapterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetChapterLogic {
	return &GetChapterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetChapter 联合 novels 表校验归属权并返回章节详情。
func (l *GetChapterLogic) GetChapter(in *pb.ChapterIdReq) (*pb.ChapterResp, error) {
	ch, err := l.svcCtx.Repo.Chapter.FindOwned(l.ctx, in.UserId, in.Id)
	if err != nil {
		return nil, err
	}
	return &pb.ChapterResp{Chapter: chapterToPB(ch)}, nil
}
