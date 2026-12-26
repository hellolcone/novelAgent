package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// ListPipelinePresetsLogic 处理获取写作管道方案列表 RPC 请求。
type ListPipelinePresetsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPipelinePresetsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPipelinePresetsLogic {
	return &ListPipelinePresetsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListPipelinePresetsLogic) ListPipelinePresets(in *pb.ListPipelinePresetsReq) (*pb.ListPipelinePresetsResp, error) {
	presets, err := l.svcCtx.Pipeline.ListPresets(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.PipelinePreset, 0, len(presets))
	for i := range presets {
		out = append(out, pipelinePresetToPB(&presets[i]))
	}
	return &pb.ListPipelinePresetsResp{Presets: out}, nil
}
