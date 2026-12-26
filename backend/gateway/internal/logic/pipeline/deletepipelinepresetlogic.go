package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeletePipelinePresetLogic 负责删除用户自定义写作管道方案。
type DeletePipelinePresetLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDeletePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePipelinePresetLogic {
	return &DeletePipelinePresetLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeletePipelinePresetLogic) DeletePipelinePreset(req *types.PipelinePresetIdReq) (*types.EmptyResp, error) {
	if _, err := l.svcCtx.AgentRpc.DeletePipelinePreset(l.ctx, &pb.PipelinePresetIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	}); err != nil {
		return nil, err
	}
	return &types.EmptyResp{}, nil
}
