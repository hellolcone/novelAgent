package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/service/pipeline"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// UpsertPipelineNodeLogic 处理新增或覆写创作管道节点配置 RPC 请求。
type UpsertPipelineNodeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpsertPipelineNodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPipelineNodeLogic {
	return &UpsertPipelineNodeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpsertPipelineNodeLogic) UpsertPipelineNode(in *pb.UpsertPipelineNodeReq) (*pb.UpsertPipelineNodeResp, error) {
	if in.Node == nil {
		return nil, errx.ErrInvalidParam
	}
	node, err := l.svcCtx.Pipeline.UpsertNode(l.ctx, in.UserId, pipeline.UpsertNodeInput{
		Key:          in.Node.Key,
		Name:         in.Node.Name,
		EnName:       in.Node.EnName,
		ShortDesc:    in.Node.ShortDesc,
		SystemPrompt: in.Node.SystemPrompt,
		Model:        in.Node.Model,
		SortOrder:    in.Node.SortOrder,
	})
	if err != nil {
		return nil, err
	}
	return &pb.UpsertPipelineNodeResp{Node: pipelineNodeToPB(node)}, nil
}
