package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/service/llmconfig"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// TestLLMConfigLogic 处理测试用户大模型接口连通性 RPC 请求。
type TestLLMConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewTestLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TestLLMConfigLogic {
	return &TestLLMConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// TestLLMConfig 测试用户当前（或表单中临时输入的）大模型配置是否连通可用。
func (l *TestLLMConfigLogic) TestLLMConfig(in *pb.TestLLMConfigReq) (*pb.TestLLMConfigResp, error) {
	if in.UserId <= 0 {
		return nil, errx.ErrInvalidParam
	}

	cfg, err := l.svcCtx.LLMConfig.Load(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}

	// 允许测试尚未点击保存的表单内容；留空字段回退使用数据库已保存的值。
	// 安全校验：若表单覆盖了不同源（协议/域名/端口不同）的 BaseUrl 且未填写新 ApiKey，
	// 禁止复用已存储的明文 API Key，防止被发往第三方或攻击者域名。
	savedBaseURL := cfg.BaseURL
	newBaseURL := strings.TrimSpace(in.BaseUrl)
	newAPIKey := strings.TrimSpace(in.ApiKey)
	if newBaseURL != "" {
		if newAPIKey == "" && cfg.APIKey != "" && !llmconfig.SameOrigin(savedBaseURL, newBaseURL) {
			return &pb.TestLLMConfigResp{
				Ok:      false,
				Message: errx.MsgLLMBaseURLChangedNeedKey,
			}, nil
		}
		cfg.BaseURL = newBaseURL
	}
	if newAPIKey != "" {
		cfg.APIKey = newAPIKey
	}
	if v := strings.TrimSpace(in.ChatModel); v != "" {
		cfg.ChatModel = v
	}

	if !cfg.HasChatConfig() {
		return &pb.TestLLMConfigResp{
			Ok:      false,
			Message: errx.MsgLLMTestMissingFields,
		}, nil
	}
	if !llmconfig.IsValidHTTPURL(cfg.BaseURL) {
		return &pb.TestLLMConfigResp{
			Ok:      false,
			Message: errx.MsgLLMInvalidBaseURL,
		}, nil
	}

	latency, testErr := l.svcCtx.LLM.TestConnection(l.ctx, cfg)
	if testErr != nil {
		l.Errorf("TestLLMConfig user_id=%d 连接测试失败: %v", in.UserId, testErr)
		return &pb.TestLLMConfigResp{
			Ok:        false,
			Message:   llm.PublicErrorMessage(testErr),
			LatencyMs: latency.Milliseconds(),
		}, nil
	}

	return &pb.TestLLMConfigResp{
		Ok:        true,
		Message:   fmt.Sprintf("连接成功（模型 %s，耗时 %d ms）", cfg.ChatModel, latency.Milliseconds()),
		LatencyMs: latency.Milliseconds(),
	}, nil
}
