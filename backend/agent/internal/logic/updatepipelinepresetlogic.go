package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/service/pipeline"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// UpdatePipelinePresetLogic 处理更新写作管道方案 RPC 请求。
type UpdatePipelinePresetLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdatePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePipelinePresetLogic {
	return &UpdatePipelinePresetLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdatePipelinePresetLogic) UpdatePipelinePreset(in *pb.UpdatePipelinePresetReq) (*pb.PipelinePresetResp, error) {
	preset, err := l.svcCtx.Pipeline.UpdatePreset(l.ctx, in.UserId, in.Id, pipeline.PresetInput{
		Name:        in.Name,
		Description: in.Description,
		Mode:        in.Mode,
		NodeKeys:    in.NodeKeys,
	})
	if err != nil {
		return nil, err
	}
	return &pb.PipelinePresetResp{Preset: pipelinePresetToPB(preset)}, nil
}
