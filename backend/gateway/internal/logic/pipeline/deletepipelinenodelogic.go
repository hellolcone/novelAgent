package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeletePipelineNodeLogic 负责删除用户自定义节点。
type DeletePipelineNodeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDeletePipelineNodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePipelineNodeLogic {
	return &DeletePipelineNodeLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeletePipelineNodeLogic) DeletePipelineNode(req *types.DeletePipelineNodeReq) (*types.EmptyResp, error) {
	if _, err := l.svcCtx.AgentRpc.DeletePipelineNode(l.ctx, &pb.DeletePipelineNodeReq{
		UserId: ctxdata.UserID(l.ctx),
		Key:    req.Key,
	}); err != nil {
		return nil, err
	}
	return &types.EmptyResp{}, nil
}
