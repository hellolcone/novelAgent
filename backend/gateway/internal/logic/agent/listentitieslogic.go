package agent

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListEntitiesLogic 负责查询小说的结构化记忆实体列表（支持按实体类型筛选）。
type ListEntitiesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewListEntitiesLogic 创建实体列表查询逻辑实例。
func NewListEntitiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListEntitiesLogic {
	return &ListEntitiesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// ListEntities 调用 agent.rpc 获取结构化记忆实体，空列表保证返回 []。
func (l *ListEntitiesLogic) ListEntities(req *types.ListEntitiesReq) (*types.ListEntitiesResp, error) {
	r, err := l.svcCtx.AgentRpc.ListEntities(l.ctx, &pb.ListEntitiesReq{
		UserId:  ctxdata.UserID(l.ctx),
		NovelId: req.NovelId,
		Type:    req.Type,
	})
	if err != nil {
		return nil, err
	}
	entities := make([]types.Entity, 0, len(r.Entities))
	for _, e := range r.Entities {
		entities = append(entities, entityFromPB(e))
	}
	return &types.ListEntitiesResp{Entities: entities}, nil
}

// entityFromPB 将 protobuf Entity 转换为对外 HTTP 响应结构。
func entityFromPB(e *pb.Entity) types.Entity {
	if e == nil {
		return types.Entity{}
	}
	return types.Entity{
		Id:       e.Id,
		NovelId:  e.NovelId,
		Type:     e.Type,
		Name:     e.Name,
		DataJson: e.DataJson,
	}
}
