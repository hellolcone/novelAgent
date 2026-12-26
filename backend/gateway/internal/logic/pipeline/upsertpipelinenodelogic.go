package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpsertPipelineNodeLogic 负责新增自定义节点或覆写指定 key 的节点配置。
type UpsertPipelineNodeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUpsertPipelineNodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPipelineNodeLogic {
	return &UpsertPipelineNodeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpsertPipelineNodeLogic) UpsertPipelineNode(req *types.UpsertPipelineNodeReq) (*types.PipelineNode, error) {
	r, err := l.svcCtx.AgentRpc.UpsertPipelineNode(l.ctx, &pb.UpsertPipelineNodeReq{
		UserId: ctxdata.UserID(l.ctx),
		Node: &pb.PipelineNode{
			Key:          req.Key,
			Name:         req.Name,
			EnName:       req.EnName,
			ShortDesc:    req.ShortDesc,
			SystemPrompt: req.SystemPrompt,
			Model:        req.Model,
			SortOrder:    req.SortOrder,
		},
	})
	if err != nil {
		return nil, err
	}
	node := pipelineNodeFromPB(r.Node)
	return &node, nil
}
