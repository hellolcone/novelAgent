package chapter

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListChaptersLogic 负责查询指定小说的全部章节目录。
type ListChaptersLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewListChaptersLogic 创建章节目录查询逻辑实例。
func NewListChaptersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListChaptersLogic {
	return &ListChaptersLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// ListChapters 调用 agent.rpc 获取按序号排列的章节列表，空列表保证返回 []。
func (l *ListChaptersLogic) ListChapters(req *types.ListChaptersReq) (*types.ListChaptersResp, error) {
	r, err := l.svcCtx.AgentRpc.ListChapters(l.ctx, &pb.ListChaptersReq{
		UserId:  ctxdata.UserID(l.ctx),
		NovelId: req.NovelId,
	})
	if err != nil {
		return nil, err
	}
	chapters := make([]types.Chapter, 0, len(r.Chapters))
	for _, c := range r.Chapters {
		chapters = append(chapters, chapterFromPB(c))
	}
	return &types.ListChaptersResp{Chapters: chapters}, nil
}
