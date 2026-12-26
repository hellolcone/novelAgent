package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// UpdateNovelLogic 处理更新小说元数据、世界观与文风指南 RPC 请求。
type UpdateNovelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateNovelLogic {
	return &UpdateNovelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateNovel 单条 SQL 校验归属权并精准更新允许修改的小说字段。
func (l *UpdateNovelLogic) UpdateNovel(in *pb.UpdateNovelReq) (*pb.NovelResp, error) {
	title := strings.TrimSpace(in.Title)
	genre := strings.TrimSpace(in.Genre)
	if !isValidText(title, maxNovelTitleRunes) || !isWithinRunes(genre, maxNovelGenreRunes) {
		return nil, errx.ErrInvalidParam
	}

	novel, err := l.svcCtx.Repo.Novel.UpdateOwned(
		l.ctx,
		in.UserId,
		in.Id,
		title,
		genre,
		in.Synopsis,
		in.WorldSetting,
		in.StyleGuide,
	)
	if err != nil {
		return nil, err
	}
	return &pb.NovelResp{Novel: novelToPB(novel)}, nil
}
