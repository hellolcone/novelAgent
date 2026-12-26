package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// ListNovelsLogic 处理分页查询当前用户书架小说列表 RPC 请求。
type ListNovelsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListNovelsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListNovelsLogic {
	return &ListNovelsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListNovels 按 updated_at 倒序分页返回当前用户的小说列表及总数。
func (l *ListNovelsLogic) ListNovels(in *pb.ListNovelsReq) (*pb.ListNovelsResp, error) {
	if in.UserId <= 0 {
		return nil, errx.ErrInvalidParam
	}
	page := in.Page
	if page < 1 {
		page = 1
	} else if page > 10000 {
		page = 10000
	}
	pageSize := in.PageSize
	if pageSize < 1 {
		pageSize = 20
	} else if pageSize > 100 {
		pageSize = 100
	}

	rows, total, err := l.svcCtx.Repo.Novel.ListByUser(l.ctx, in.UserId, page, pageSize)
	if err != nil {
		return nil, err
	}

	out := make([]*pb.Novel, 0, len(rows))
	for _, row := range rows {
		out = append(out, novelToPB(row))
	}
	return &pb.ListNovelsResp{Novels: out, Total: total}, nil
}
