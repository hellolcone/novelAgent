package chapter

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdateChapterLogic 负责保存或更新章节标题、细纲与正文。
type UpdateChapterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewUpdateChapterLogic 创建更新章节逻辑实例。
func NewUpdateChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateChapterLogic {
	return &UpdateChapterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// UpdateChapter 调用 agent.rpc 更新章节内容并重新统计字数。
func (l *UpdateChapterLogic) UpdateChapter(req *types.UpdateChapterReq) (*types.Chapter, error) {
	r, err := l.svcCtx.AgentRpc.UpdateChapter(l.ctx, &pb.UpdateChapterReq{
		UserId:      ctxdata.UserID(l.ctx),
		Id:          req.Id,
		Title:       req.Title,
		Outline:     req.Outline,
		Content:     req.Content,
		SaveSummary: req.SaveSummary,
		SaveChunks:  req.SaveChunks,
	})
	if err != nil {
		return nil, err
	}
	ch := chapterFromPB(r.Chapter)
	return &ch, nil
}
