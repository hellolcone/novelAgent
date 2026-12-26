package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/redisx"
)

// CreateChapterLogic 处理在指定小说下新建章节 RPC 请求。
type CreateChapterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateChapterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateChapterLogic {
	return &CreateChapterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateChapter 在事务内对所属小说加行级悲观锁（FOR UPDATE）校验归属权并分配序号，
// 防止同书并发建章产生重复序号；创建成功后异步同步章节长期记忆。
func (l *CreateChapterLogic) CreateChapter(in *pb.CreateChapterReq) (*pb.ChapterResp, error) {
	title := strings.TrimSpace(in.Title)
	if in.UserId <= 0 || in.NovelId <= 0 || !isValidText(title, maxChapterTitleRunes) ||
		!isWithinRunes(in.Outline, maxChapterOutlineRunes) ||
		!isWithinRunes(in.Content, maxChapterContentRunes) {
		return nil, errx.ErrInvalidParam
	}

	if err := checkCreateDedup(l.ctx, l.svcCtx.Redis, redisx.DedupCreateChapter, in.UserId, in.NovelId, in.Seq, title); err != nil {
		return nil, err
	}

	ch := &model.Chapter{
		NovelID:   in.NovelId,
		Seq:       in.Seq,
		Title:     title,
		Outline:   in.Outline,
		Content:   in.Content,
		WordCount: countWords(in.Content),
	}
	if err := l.svcCtx.Repo.Chapter.CreateWithLock(l.ctx, in.UserId, ch); err != nil {
		return nil, err
	}

	// 新建章节若带有初始正文，默认按正文切块异步建记忆（不自动调对话模型生成摘要）
	if strings.TrimSpace(ch.Content) != "" {
		syncChapterMemoryAsync(l.svcCtx, in.UserId, ch.NovelID, ch.ID, memorysync.Options{
			SaveChunks: true,
		})
	}

	return &pb.ChapterResp{Chapter: chapterToPB(ch)}, nil
}
