package novel

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// GetNovelLogic 负责查询单部小说详情。
type GetNovelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewGetNovelLogic 创建小说详情查询逻辑实例。
func NewGetNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetNovelLogic {
	return &GetNovelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// GetNovel 调用 agent.rpc 获取指定小说详情（后端会校验小说归属权）。
func (l *GetNovelLogic) GetNovel(req *types.NovelIdReq) (*types.Novel, error) {
	r, err := l.svcCtx.AgentRpc.GetNovel(l.ctx, &pb.NovelIdReq{
		UserId: ctxdata.UserID(l.ctx),
		Id:     req.Id,
	})
	if err != nil {
		return nil, err
	}
	n := novelFromPB(r.Novel)
	return &n, nil
}
