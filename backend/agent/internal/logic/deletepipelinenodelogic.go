package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// DeletePipelineNodeLogic 处理删除用户自定义管道节点 RPC 请求。
type DeletePipelineNodeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeletePipelineNodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePipelineNodeLogic {
	return &DeletePipelineNodeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeletePipelineNodeLogic) DeletePipelineNode(in *pb.DeletePipelineNodeReq) (*pb.EmptyResp, error) {
	if err := l.svcCtx.Pipeline.DeleteNode(l.ctx, in.UserId, in.Key); err != nil {
		return nil, err
	}
	return &pb.EmptyResp{}, nil
}
