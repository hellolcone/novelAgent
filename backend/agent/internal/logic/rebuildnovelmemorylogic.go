package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// RebuildNovelMemoryLogic 处理覆盖小说向量绑定并异步重建全书记忆向量的 RPC 请求。
type RebuildNovelMemoryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRebuildNovelMemoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RebuildNovelMemoryLogic {
	return &RebuildNovelMemoryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RebuildNovelMemory 覆盖小说绑定的向量模型/维度，清空旧向量，并将全书章节投入后台同步队列重建。
func (l *RebuildNovelMemoryLogic) RebuildNovelMemory(in *pb.NovelIdReq) (*pb.RebuildNovelMemoryResp, error) {
	llmCfg, err := l.svcCtx.LLMConfig.Load(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}

	var newModel string
	var newDim int32
	if llmCfg.HasEmbedConfig() && llmCfg.EmbeddingDimension > 0 {
		newModel = llmCfg.EmbeddingModel
		newDim = int32(llmCfg.EmbeddingDimension)
	}

	if err := l.svcCtx.Repo.Novel.ResetEmbeddingAndClearVectors(l.ctx, in.UserId, in.Id, newModel, newDim); err != nil {
		return nil, err
	}

	var queued int32
	if newModel != "" {
		chapterIDs, chErr := l.svcCtx.Repo.Chapter.ListIDsByNovel(l.ctx, in.Id)
		if chErr != nil {
			return nil, chErr
		}
		for _, chapterID := range chapterIDs {
			if chapterID <= 0 {
				continue
			}
			// 覆盖重建向量时复用已有摘要（不重调对话模型省 Token），同时重新对正文分块算向量
			syncChapterMemoryAsync(l.svcCtx, in.UserId, in.Id, chapterID, memorysync.Options{
				SaveSummary:     true,
				GenerateSummary: false,
				SaveChunks:      true,
			})
			queued++
		}
	}

	return &pb.RebuildNovelMemoryResp{
		QueuedChapters: queued,
		EmbeddingModel: newModel,
		EmbeddingDim:   newDim,
	}, nil
}
