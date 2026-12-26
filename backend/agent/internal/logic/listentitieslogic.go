package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
)

// ListEntitiesLogic 处理查询小说结构化记忆实体列表 RPC 请求。
type ListEntitiesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListEntitiesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListEntitiesLogic {
	return &ListEntitiesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListEntities 校验小说归属权后返回记忆实体列表，支持按 type 可选过滤。
func (l *ListEntitiesLogic) ListEntities(in *pb.ListEntitiesReq) (*pb.ListEntitiesResp, error) {
	if _, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId); err != nil {
		return nil, err
	}

	rows, err := l.svcCtx.Repo.Entity.ListByNovel(l.ctx, in.NovelId, strings.TrimSpace(in.Type), 0)
	if err != nil {
		return nil, err
	}

	out := make([]*pb.Entity, 0, len(rows))
	for _, row := range rows {
		out = append(out, entityToPB(row))
	}
	return &pb.ListEntitiesResp{Entities: out}, nil
}
