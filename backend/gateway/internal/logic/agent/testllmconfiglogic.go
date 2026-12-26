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

// testLLMConfigRPCTimeout 遵循三层梯度（HTTP 22s > gRPC 客户端 18s > agent.rpc 服务端 15s），
// 确保服务端超时或结构化探测结果优先返回，而非触发网关裸 503。
const testLLMConfigRPCTimeout = 18 * time.Second

// TestLLMConfigLogic 负责测试大模型连通性的网关转发逻辑。
type TestLLMConfigLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewTestLLMConfigLogic 创建测试 LLM 连通性逻辑实例。
func NewTestLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TestLLMConfigLogic {
	return &TestLLMConfigLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// TestLLMConfig 调用 agent.rpc 对用户当前或临时填写的大模型参数发起探测验证。
func (l *TestLLMConfigLogic) TestLLMConfig(req *types.TestLLMConfigReq) (*types.TestLLMConfigResp, error) {
	r, err := l.svcCtx.AgentRpc.TestLLMConfig(l.ctx, &pb.TestLLMConfigReq{
		UserId:    ctxdata.UserID(l.ctx),
		BaseUrl:   req.BaseUrl,
		ApiKey:    req.ApiKey,
		ChatModel: req.ChatModel,
	}, zrpc.WithCallTimeout(testLLMConfigRPCTimeout))
	if err != nil {
		return nil, err
	}
	return &types.TestLLMConfigResp{
		Ok:        r.Ok,
		Message:   r.Message,
		LatencyMs: r.LatencyMs,
	}, nil
}
