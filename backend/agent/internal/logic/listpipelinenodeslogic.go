package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// ListPipelineNodesLogic 处理获取创作管道节点列表 RPC 请求。
type ListPipelineNodesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPipelineNodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPipelineNodesLogic {
	return &ListPipelineNodesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPipelineNodesLogic) ListPipelineNodes(in *pb.ListPipelineNodesReq) (*pb.ListPipelineNodesResp, error) {
	nodes, err := l.svcCtx.Pipeline.ListNodes(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.PipelineNode, 0, len(nodes))
	for i := range nodes {
		out = append(out, pipelineNodeToPB(&nodes[i]))
	}
	return &pb.ListPipelineNodesResp{Nodes: out}, nil
}
