package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/service/pipeline"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/redisx"
)

// CreatePipelinePresetLogic 处理新建自定义写作管道方案 RPC 请求。
type CreatePipelinePresetLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePipelinePresetLogic {
	return &CreatePipelinePresetLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreatePipelinePresetLogic) CreatePipelinePreset(in *pb.CreatePipelinePresetReq) (*pb.PipelinePresetResp, error) {
	if err := checkCreateDedup(l.ctx, l.svcCtx.Redis, redisx.DedupCreatePipelinePreset, in.UserId, in.Name, in.Mode, strings.Join(in.NodeKeys, ",")); err != nil {
		return nil, err
	}
	preset, err := l.svcCtx.Pipeline.CreatePreset(l.ctx, in.UserId, pipeline.PresetInput{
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
