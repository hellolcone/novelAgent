package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// RebuildNovelMemoryLogic 负责触发小说向量绑定覆盖与记忆向量异步重建。
type RebuildNovelMemoryLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewRebuildNovelMemoryLogic 创建小说向量重建逻辑实例。
func NewRebuildNovelMemoryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RebuildNovelMemoryLogic {
	return &RebuildNovelMemoryLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// RebuildNovelMemory 调用 agent.rpc 清空本书旧向量、覆盖绑定当前模型配置并排队重建全部章节记忆。
func (l *RebuildNovelMemoryLogic) RebuildNovelMemory(req *types.RebuildNovelMemoryReq) (*types.RebuildNovelMemoryResp, error) {
	r, err := l.svcCtx.AgentRpc.RebuildNovelMemory(l.ctx, &pb.NovelIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.NovelId,
	})
	if err != nil {
		return nil, err
	}
	return &types.RebuildNovelMemoryResp{
		QueuedChapters: r.QueuedChapters,
		EmbeddingModel: r.EmbeddingModel,
		EmbeddingDim:   r.EmbeddingDim,
	}, nil
}
