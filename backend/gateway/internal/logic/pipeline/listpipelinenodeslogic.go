package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListPipelineNodesLogic 负责查询当前用户可用的全部创作管道节点（内置 + 自定义）。
type ListPipelineNodesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListPipelineNodesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPipelineNodesLogic {
	return &ListPipelineNodesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListPipelineNodesLogic) ListPipelineNodes() (*types.ListPipelineNodesResp, error) {
	r, err := l.svcCtx.AgentRpc.ListPipelineNodes(l.ctx, &pb.ListPipelineNodesReq{
		UserId: ctxdata.UserID(l.ctx),
	})
	if err != nil {
		return nil, err
	}
	nodes := make([]types.PipelineNode, 0, len(r.Nodes))
	for _, node := range r.Nodes {
		nodes = append(nodes, pipelineNodeFromPB(node))
	}
	return &types.ListPipelineNodesResp{Nodes: nodes}, nil
}

func pipelineNodeFromPB(n *pb.PipelineNode) types.PipelineNode {
	if n == nil {
		return types.PipelineNode{}
	}
	return types.PipelineNode{
		Id:           n.Id,
		Key:          n.Key,
		Name:         n.Name,
		EnName:       n.EnName,
		ShortDesc:    n.ShortDesc,
		SystemPrompt: n.SystemPrompt,
		Model:        n.Model,
		Builtin:      n.Builtin,
		SortOrder:    n.SortOrder,
	}
}

func pipelinePresetFromPB(p *pb.PipelinePreset) types.PipelinePreset {
	if p == nil {
		return types.PipelinePreset{}
	}
	keys := p.NodeKeys
	if keys == nil {
		keys = []string{}
	}
	return types.PipelinePreset{
		Id:          p.Id,
		PresetKey:   p.PresetKey,
		Name:        p.Name,
		Description: p.Description,
		Mode:        p.Mode,
		NodeKeys:    keys,
		Builtin:     p.Builtin,
		IsDefault:   p.IsDefault,
		SortOrder:   p.SortOrder,
	}
}
