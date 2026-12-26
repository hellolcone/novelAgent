package logic

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// UpdateEntityLogic 处理人工修正结构化记忆实体 RPC 请求。
type UpdateEntityLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateEntityLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateEntityLogic {
	return &UpdateEntityLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateEntity 单条 SQL 校验归属权并原子更新记忆实体。
func (l *UpdateEntityLogic) UpdateEntity(in *pb.UpdateEntityReq) (*pb.UpdateEntityResp, error) {
	if in.UserId <= 0 || in.Entity == nil || in.Entity.Id <= 0 || in.Entity.NovelId <= 0 {
		return nil, errx.ErrInvalidParam
	}
	name := strings.TrimSpace(in.Entity.Name)
	dataJSON := strings.TrimSpace(in.Entity.DataJson)
	if !isValidText(name, maxEntityNameRunes) || dataJSON == "" || !json.Valid([]byte(dataJSON)) {
		return nil, errx.ErrInvalidParam
	}

	ent, err := l.svcCtx.Repo.Entity.UpdateOwned(l.ctx, in.UserId, in.Entity.NovelId, in.Entity.Id, name, dataJSON)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateEntityResp{Entity: entityToPB(ent)}, nil
}
