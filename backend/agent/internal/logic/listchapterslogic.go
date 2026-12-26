package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// ListChaptersLogic 处理查询指定小说章节目录 RPC 请求。
type ListChaptersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListChaptersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChaptersLogic {
	return &ListChaptersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListChapters 校验小说归属权后按 seq 升序返回全部章节。
func (l *ListChaptersLogic) ListChapters(in *pb.ListChaptersReq) (*pb.ListChaptersResp, error) {
	if _, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId); err != nil {
		return nil, err
	}

	// 目录查询省略正文大字段 content，避免长篇小说打开工作台时一次性加载全部正文
	rows, err := l.svcCtx.Repo.Chapter.ListSummaryByNovel(l.ctx, in.NovelId)
	if err != nil {
		return nil, err
	}

	out := make([]*pb.Chapter, 0, len(rows))
	for _, row := range rows {
		out = append(out, chapterToPB(row))
	}
	return &pb.ListChaptersResp{Chapters: out}, nil
}
