package pipeline

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListPipelinePresetsLogic 负责查询当前用户的常用写作管道方案列表。
type ListPipelinePresetsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListPipelinePresetsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPipelinePresetsLogic {
	return &ListPipelinePresetsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListPipelinePresetsLogic) ListPipelinePresets() (*types.ListPipelinePresetsResp, error) {
	r, err := l.svcCtx.AgentRpc.ListPipelinePresets(l.ctx, &pb.ListPipelinePresetsReq{
		UserId: ctxdata.UserID(l.ctx),
	})
	if err != nil {
		return nil, err
	}
	presets := make([]types.PipelinePreset, 0, len(r.Presets))
	for _, p := range r.Presets {
		presets = append(presets, pipelinePresetFromPB(p))
	}
	return &types.ListPipelinePresetsResp{Presets: presets}, nil
}
