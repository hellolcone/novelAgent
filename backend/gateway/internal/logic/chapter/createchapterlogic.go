package chapter

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// CreateChapterLogic 负责在指定小说下新建章节。
type CreateChapterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewCreateChapterLogic 创建新建章节逻辑实例。
func NewCreateChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateChapterLogic {
	return &CreateChapterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// CreateChapter 调用 agent.rpc 在指定小说下创建新章节。
func (l *CreateChapterLogic) CreateChapter(req *types.CreateChapterReq) (*types.Chapter, error) {
	r, err := l.svcCtx.AgentRpc.CreateChapter(l.ctx, &pb.CreateChapterReq{
		UserId:  ctxdata.UserID(l.ctx),
		NovelId: req.NovelId,
		Seq:     req.Seq,
		Title:   req.Title,
		Outline: req.Outline,
		Content: req.Content,
	})
	if err != nil {
		return nil, err
	}
	ch := chapterFromPB(r.Chapter)
	return &ch, nil
}

// chapterFromPB 将 protobuf Chapter 转换为对外 HTTP 响应结构。
func chapterFromPB(c *pb.Chapter) types.Chapter {
	if c == nil {
		return types.Chapter{}
	}
	return types.Chapter{
		Id:        c.Id,
		NovelId:   c.NovelId,
		Seq:       c.Seq,
		Title:     c.Title,
		Outline:   c.Outline,
		Content:   c.Content,
		Summary:   c.Summary,
		WordCount: c.WordCount,
		UpdatedAt: c.UpdatedAt,
	}
}
