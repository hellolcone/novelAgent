package novel

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// CreateNovelLogic 负责将新建小说请求转发至 agent.rpc。
type CreateNovelLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewCreateNovelLogic 创建新建小说逻辑实例。
func NewCreateNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateNovelLogic {
	return &CreateNovelLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// CreateNovel 携带当前登录用户 ID 调用 agent.rpc 创建小说。
func (l *CreateNovelLogic) CreateNovel(req *types.NovelBody) (*types.Novel, error) {
	r, err := l.svcCtx.AgentRpc.CreateNovel(l.ctx, &pb.CreateNovelReq{
		UserId:       ctxdata.UserID(l.ctx),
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

// novelFromPB 将 protobuf Novel 转换为对外 HTTP 响应结构。
func novelFromPB(n *pb.Novel) types.Novel {
	if n == nil {
		return types.Novel{}
	}
	return types.Novel{
		Id:             n.Id,
		Title:          n.Title,
		Genre:          n.Genre,
		Synopsis:       n.Synopsis,
		WorldSetting:   n.WorldSetting,
		StyleGuide:     n.StyleGuide,
		EmbeddingModel: n.EmbeddingModel,
		EmbeddingDim:   n.EmbeddingDim,
		CreatedAt:      n.CreatedAt,
		UpdatedAt:      n.UpdatedAt,
	}
}
