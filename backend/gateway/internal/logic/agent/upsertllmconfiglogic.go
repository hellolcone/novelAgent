package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpsertLLMConfigLogic 负责保存或更新当前用户大模型配置的网关转发逻辑。
type UpsertLLMConfigLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewUpsertLLMConfigLogic 创建保存 LLM 配置逻辑实例。
func NewUpsertLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertLLMConfigLogic {
	return &UpsertLLMConfigLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// UpsertLLMConfig 调用 agent.rpc 加密保存或更新用户的大模型配置。
func (l *UpsertLLMConfigLogic) UpsertLLMConfig(req *types.UpsertLLMConfigReq) (*types.LLMConfig, error) {
	r, err := l.svcCtx.AgentRpc.UpsertLLMConfig(l.ctx, &pb.UpsertLLMConfigReq{
		UserId:             ctxdata.UserID(l.ctx),
		Preset:             req.Preset,
		BaseUrl:            req.BaseUrl,
		ApiKey:             req.ApiKey,
		ClearApiKey:        req.ClearApiKey,
		ChatModel:          req.ChatModel,
		EmbeddingModel:     req.EmbeddingModel,
		EmbeddingDimension: req.EmbeddingDimension,
		Temperature:        req.Temperature,
		TopP:               req.TopP,
		MaxTokens:          req.MaxTokens,
	})
	if err != nil {
		return nil, err
	}
	return llmConfigFromPB(r.Config), nil
}
