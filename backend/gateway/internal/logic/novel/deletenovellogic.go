package novel

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// DeleteNovelLogic 负责删除指定小说及其关联数据。
type DeleteNovelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewDeleteNovelLogic 创建删除小说逻辑实例。
func NewDeleteNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteNovelLogic {
	return &DeleteNovelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// DeleteNovel 调用 agent.rpc 删除当前用户拥有的指定小说。
func (l *DeleteNovelLogic) DeleteNovel(req *types.NovelIdReq) (*types.EmptyResp, error) {
	_, err := l.svcCtx.AgentRpc.DeleteNovel(l.ctx, &pb.NovelIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	return &types.EmptyResp{}, nil
}
