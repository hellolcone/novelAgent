package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// GetLLMConfigLogic 负责查询当前用户大模型配置的网关转发逻辑。
type GetLLMConfigLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewGetLLMConfigLogic 创建获取 LLM 配置逻辑实例。
func NewGetLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLLMConfigLogic {
	return &GetLLMConfigLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// GetLLMConfig 调用 agent.rpc 获取当前用户的脱敏大模型配置。
func (l *GetLLMConfigLogic) GetLLMConfig() (*types.LLMConfig, error) {
	r, err := l.svcCtx.AgentRpc.GetLLMConfig(l.ctx, &pb.GetLLMConfigReq{
		UserId: ctxdata.UserID(l.ctx),
	})
	if err != nil {
		return nil, err
	}
	return llmConfigFromPB(r.Config), nil
}

// llmConfigFromPB 将 agent.rpc 返回的 protobuf LLMConfig 转换为网关 HTTP 响应结构。
func llmConfigFromPB(c *pb.LLMConfig) *types.LLMConfig {
	if c == nil {
		return &types.LLMConfig{}
	}
	return &types.LLMConfig{
		Preset:             c.Preset,
		BaseUrl:            c.BaseUrl,
		HasApiKey:          c.HasApiKey,
		ApiKeyMasked:       c.ApiKeyMasked,
		ChatModel:          c.ChatModel,
		EmbeddingModel:     c.EmbeddingModel,
		EmbeddingDimension: c.EmbeddingDimension,
		Temperature:        c.Temperature,
		TopP:               c.TopP,
		MaxTokens:          c.MaxTokens,
		UpdatedAt:          c.UpdatedAt,
	}
}
