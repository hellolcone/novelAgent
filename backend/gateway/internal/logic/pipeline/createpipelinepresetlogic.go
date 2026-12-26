package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// CreatePipelinePresetLogic 负责新建用户自定义写作管道方案。
type CreatePipelinePresetLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCreatePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePipelinePresetLogic {
	return &CreatePipelinePresetLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CreatePipelinePresetLogic) CreatePipelinePreset(req *types.CreatePipelinePresetReq) (*types.PipelinePreset, error) {
	r, err := l.svcCtx.AgentRpc.CreatePipelinePreset(l.ctx, &pb.CreatePipelinePresetReq{
		UserId:      ctxdata.UserID(l.ctx),
		Name:        req.Name,
		Description: req.Description,
		Mode:        req.Mode,
		NodeKeys:    req.NodeKeys,
	})
	if err != nil {
		return nil, err
	}
	preset := pipelinePresetFromPB(r.Preset)
	return &preset, nil
}
