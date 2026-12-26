package novel

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdateNovelLogic 负责更新小说元数据、世界观与文风配置。
type UpdateNovelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewUpdateNovelLogic 创建更新小说逻辑实例。
func NewUpdateNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateNovelLogic {
	return &UpdateNovelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// UpdateNovel 调用 agent.rpc 更新指定小说信息。
func (l *UpdateNovelLogic) UpdateNovel(req *types.UpdateNovelReq) (*types.Novel, error) {
	r, err := l.svcCtx.AgentRpc.UpdateNovel(l.ctx, &pb.UpdateNovelReq{
		UserId:       ctxdata.UserID(l.ctx),
		Id:           req.Id,
		Title:        req.Title,
		Genre:        req.Genre,
		Synopsis:     req.Synopsis,
		WorldSetting: req.WorldSetting,
		StyleGuide:   req.StyleGuide,
	})
	if err != nil {
		return nil, err
	}
	n := novelFromPB(r.Novel)
	return &n, nil
}
