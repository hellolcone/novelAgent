package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// UpdateChapterLogic 处理保存/更新章节标题、细纲与正文 RPC 请求。
type UpdateChapterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateChapterLogic {
	return &UpdateChapterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateChapter 在事务内校验归属权、精准更新章节字段（避免覆盖 summary），并同步刷新小说 updated_at。
func (l *UpdateChapterLogic) UpdateChapter(in *pb.UpdateChapterReq) (*pb.ChapterResp, error) {
	title := strings.TrimSpace(in.Title)
	if in.UserId <= 0 || in.Id <= 0 || !isValidText(title, maxChapterTitleRunes) ||
		!isWithinRunes(in.Outline, maxChapterOutlineRunes) ||
		!isWithinRunes(in.Content, maxChapterContentRunes) {
		return nil, errx.ErrInvalidParam
	}

	ch, err := l.svcCtx.Repo.Chapter.UpdateOwned(
		l.ctx, in.UserId, in.Id, title, in.Outline, in.Content, countWords(in.Content),
	)
	if err != nil {
		return nil, err
	}

	// 仅当用户勾选了「保存摘要」或「正文切块」时，才异步执行记忆同步（自动保存两者均为 false，零额外开销）
	if in.SaveSummary || in.SaveChunks {
		syncChapterMemoryAsync(l.svcCtx, in.UserId, ch.NovelID, ch.ID, memorysync.Options{
			SaveSummary:     in.SaveSummary,
			GenerateSummary: in.SaveSummary,
			SaveChunks:      in.SaveChunks,
		})
	}

	return &pb.ChapterResp{Chapter: chapterToPB(ch)}, nil
}
