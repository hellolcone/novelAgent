package agent

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// searchMemoryCallTimeout 遵循三层梯度（HTTP 35s > gRPC 客户端 32s > agent.rpc 服务端 30s），
// 避免被 AgentRpc.Timeout（15s）提前截断，同时避免 HTTP TimeoutHandler 抢先返回裸 503。
const searchMemoryCallTimeout = 32 * time.Second

// SearchMemoryLogic 负责按语义相似度检索小说的长期记忆片段。
type SearchMemoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewSearchMemoryLogic 创建语义记忆检索逻辑实例。
func NewSearchMemoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SearchMemoryLogic {
	return &SearchMemoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// SearchMemory 调用 agent.rpc 执行向量检索，并将召回结果转换为 HTTP 响应。
func (l *SearchMemoryLogic) SearchMemory(req *types.SearchMemoryReq) (*types.SearchMemoryResp, error) {
	r, err := l.svcCtx.AgentRpc.SearchMemory(
		l.ctx,
		&pb.SearchMemoryReq{
			UserId:  ctxdata.UserID(l.ctx),
			NovelId: req.NovelId,
			Query:   req.Query,
			TopK:    req.TopK,
		},
		zrpc.WithCallTimeout(searchMemoryCallTimeout),
	)
	if err != nil {
		return nil, err
	}
	items := make([]types.MemoryItem, 0, len(r.Items))
	for _, it := range r.Items {
		if it == nil {
			continue
		}
		items = append(items, types.MemoryItem{
			Id:        it.Id,
			Kind:      it.Kind,
			Content:   it.Content,
			Score:     it.Score,
			ChapterId: it.ChapterId,
		})
	}
	return &types.SearchMemoryResp{
		Items:                 items,
		EmbeddingMismatch:     r.EmbeddingMismatch,
		NovelEmbeddingModel:   r.NovelEmbeddingModel,
		NovelEmbeddingDim:     r.NovelEmbeddingDim,
		CurrentEmbeddingModel: r.CurrentEmbeddingModel,
		CurrentEmbeddingDim:   r.CurrentEmbeddingDim,
	}, nil
}
