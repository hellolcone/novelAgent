package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/service/memory"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// SearchMemoryLogic 处理小说长期记忆的语义检索 RPC 请求。
type SearchMemoryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSearchMemoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SearchMemoryLogic {
	return &SearchMemoryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SearchMemory 校验归属权后委托 memory.Service 执行三级降级语义检索，并将领域结果转换为 protobuf 响应。
func (l *SearchMemoryLogic) SearchMemory(in *pb.SearchMemoryReq) (*pb.SearchMemoryResp, error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return nil, errx.ErrInvalidParam
	}
	novel, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId)
	if err != nil {
		return nil, err
	}

	res, err := l.svcCtx.Memory.SearchForNovel(l.ctx, in.UserId, novel, nil, query, int(in.TopK))
	if err != nil {
		return nil, err
	}
	return memorySearchResultToPB(res), nil
}

func memorySearchResultToPB(res *memory.SearchResult) *pb.SearchMemoryResp {
	if res == nil {
		return &pb.SearchMemoryResp{}
	}
	items := make([]*pb.MemoryItem, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, &pb.MemoryItem{
			Id:        it.ID,
			Kind:      it.Kind,
			Content:   it.Content,
			Score:     it.Score,
			ChapterId: it.ChapterID,
		})
	}
	return &pb.SearchMemoryResp{
		Items:                 items,
		EmbeddingMismatch:     res.EmbeddingMismatch,
		NovelEmbeddingModel:   res.NovelEmbeddingModel,
		NovelEmbeddingDim:     res.NovelEmbeddingDim,
		CurrentEmbeddingModel: res.CurrentEmbeddingModel,
		CurrentEmbeddingDim:   res.CurrentEmbeddingDim,
	}
}
