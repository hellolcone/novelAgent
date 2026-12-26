package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// DeletePipelinePresetLogic 处理删除用户自定义管道方案 RPC 请求。
type DeletePipelinePresetLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeletePipelinePresetLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePipelinePresetLogic {
	return &DeletePipelinePresetLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *DeletePipelinePresetLogic) DeletePipelinePreset(in *pb.PipelinePresetIdReq) (*pb.EmptyResp, error) {
	if err := l.svcCtx.Pipeline.DeletePreset(l.ctx, in.UserId, in.Id); err != nil {
		return nil, err
	}
	return &pb.EmptyResp{}, nil
}
