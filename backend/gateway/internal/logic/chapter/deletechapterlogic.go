package chapter

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeleteChapterLogic 负责删除指定章节。
type DeleteChapterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewDeleteChapterLogic 创建删除章节逻辑实例。
func NewDeleteChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteChapterLogic {
	return &DeleteChapterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// DeleteChapter 调用 agent.rpc 删除指定章节。
func (l *DeleteChapterLogic) DeleteChapter(req *types.ChapterIdReq) (*types.EmptyResp, error) {
	_, err := l.svcCtx.AgentRpc.DeleteChapter(l.ctx, &pb.ChapterIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	return &types.EmptyResp{}, nil
}
