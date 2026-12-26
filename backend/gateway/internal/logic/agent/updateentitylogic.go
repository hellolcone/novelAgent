package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdateEntityLogic 负责人工编辑或修正结构化记忆实体。
type UpdateEntityLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewUpdateEntityLogic 创建更新实体逻辑实例。
func NewUpdateEntityLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateEntityLogic {
	return &UpdateEntityLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// UpdateEntity 调用 agent.rpc 更新指定实体的名称与结构化属性 JSON。
func (l *UpdateEntityLogic) UpdateEntity(req *types.UpdateEntityReq) (*types.Entity, error) {
	r, err := l.svcCtx.AgentRpc.UpdateEntity(l.ctx, &pb.UpdateEntityReq{
		UserId: ctxdata.UserID(l.ctx),
		Entity: &pb.Entity{
			Id:       req.Id,
			NovelId:  req.NovelId,
			Name:     req.Name,
			DataJson: req.DataJson,
		},
	})
	if err != nil {
		return nil, err
	}
	ent := entityFromPB(r.Entity)
	return &ent, nil
}
