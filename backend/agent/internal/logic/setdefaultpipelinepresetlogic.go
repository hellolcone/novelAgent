package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// SetDefaultPipelinePresetLogic 处理将指定管道方案设为当前用户默认协作管道的 RPC 请求。
type SetDefaultPipelinePresetLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSetDefaultPipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SetDefaultPipelinePresetLogic {
	return &SetDefaultPipelinePresetLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SetDefaultPipelinePresetLogic) SetDefaultPipelinePreset(in *pb.PipelinePresetIdReq) (*pb.PipelinePresetResp, error) {
	preset, err := l.svcCtx.Pipeline.SetDefaultPreset(l.ctx, in.UserId, in.Id)
	if err != nil {
		return nil, err
	}
	return &pb.PipelinePresetResp{Preset: pipelinePresetToPB(preset)}, nil
}
