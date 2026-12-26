package chapter

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// GetChapterLogic 负责获取单章完整内容（含细纲、正文与摘要）。
type GetChapterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewGetChapterLogic 创建单章详情查询逻辑实例。
func NewGetChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetChapterLogic {
	return &GetChapterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// GetChapter 调用 agent.rpc 查询指定章节详情。
func (l *GetChapterLogic) GetChapter(req *types.ChapterIdReq) (*types.Chapter, error) {
	r, err := l.svcCtx.AgentRpc.GetChapter(l.ctx, &pb.ChapterIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	ch := chapterFromPB(r.Chapter)
	return &ch, nil
}
