package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// RunAgentLogic 负责向 agent.rpc 发起多角色 Agent 协作的流式调用。
type RunAgentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewRunAgentLogic 创建运行 Agent 逻辑实例。
func NewRunAgentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunAgentLogic {
	return &RunAgentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// RunAgent 建立到 agent.rpc 的服务端流，返回流客户端供 RunAgentHandler 逐帧转发为 SSE。
func (l *RunAgentLogic) RunAgent(req *types.RunAgentReq) (pb.Agent_RunAgentClient, error) {
	return l.svcCtx.AgentRpc.RunAgent(l.ctx, &pb.RunAgentReq{
		UserId:      ctxdata.UserID(l.ctx),
		NovelId:     req.NovelId,
		ChapterId:   req.ChapterId,
		Mode:        req.Mode,
		RoleKeys:    req.RoleKeys,
		Instruction: req.Instruction,
		SessionId:   req.SessionId,
	})
}
