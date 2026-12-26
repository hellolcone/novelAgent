package novel

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// ListNovelsLogic 负责分页查询当前用户的书架小说列表。
type ListNovelsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewListNovelsLogic 创建小说列表查询逻辑实例。
func NewListNovelsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListNovelsLogic {
	return &ListNovelsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// ListNovels 调用 agent.rpc 分页获取小说列表，并保证空列表序列化为 [] 而非 null。
func (l *ListNovelsLogic) ListNovels(req *types.ListNovelsReq) (*types.ListNovelsResp, error) {
	r, err := l.svcCtx.AgentRpc.ListNovels(l.ctx, &pb.ListNovelsReq{
		UserId:   ctxdata.UserID(l.ctx),
		Page:     req.Page,
		PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	novels := make([]types.Novel, 0, len(r.Novels))
	for _, n := range r.Novels {
		novels = append(novels, novelFromPB(n))
	}
	return &types.ListNovelsResp{
		Novels: novels,
		Total:  r.Total,
	}, nil
}
