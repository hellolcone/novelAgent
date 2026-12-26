package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// SetDefaultPipelinePresetLogic 负责将指定方案设为当前用户默认写作管道。
type SetDefaultPipelinePresetLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSetDefaultPipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetDefaultPipelinePresetLogic {
	return &SetDefaultPipelinePresetLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SetDefaultPipelinePresetLogic) SetDefaultPipelinePreset(req *types.PipelinePresetIdReq) (*types.PipelinePreset, error) {
	r, err := l.svcCtx.AgentRpc.SetDefaultPipelinePreset(l.ctx, &pb.PipelinePresetIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	preset := pipelinePresetFromPB(r.Preset)
	return &preset, nil
}
