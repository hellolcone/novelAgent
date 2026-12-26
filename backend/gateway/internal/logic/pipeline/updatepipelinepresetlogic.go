package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdatePipelinePresetLogic 负责更新自定义方案或覆写系统内置方案。
type UpdatePipelinePresetLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUpdatePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePipelinePresetLogic {
	return &UpdatePipelinePresetLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdatePipelinePresetLogic) UpdatePipelinePreset(req *types.UpdatePipelinePresetReq) (*types.PipelinePreset, error) {
	r, err := l.svcCtx.AgentRpc.UpdatePipelinePreset(l.ctx, &pb.UpdatePipelinePresetReq{
		UserId:      ctxdata.UserID(l.ctx),
		Id:          req.Id,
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
