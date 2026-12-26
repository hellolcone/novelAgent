package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/redisx"
)

// CreateNovelLogic 处理新建小说 RPC 请求。
type CreateNovelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateNovelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateNovelLogic {
	return &CreateNovelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateNovel 校验书名并插入 agent_svc.novels 表。
func (l *CreateNovelLogic) CreateNovel(in *pb.CreateNovelReq) (*pb.NovelResp, error) {
	title := strings.TrimSpace(in.Title)
	genre := strings.TrimSpace(in.Genre)
	if in.UserId <= 0 || !isValidText(title, maxNovelTitleRunes) || !isWithinRunes(genre, maxNovelGenreRunes) {
		return nil, errx.ErrInvalidParam
	}
	if err := checkCreateDedup(l.ctx, l.svcCtx.Redis, redisx.DedupCreateNovel, in.UserId, title, genre); err != nil {
		return nil, err
	}

	novel := &model.Novel{
		UserID:       in.UserId,
		Title:        title,
		Genre:        genre,
		Synopsis:     in.Synopsis,
		WorldSetting: in.WorldSetting,
		StyleGuide:   in.StyleGuide,
	}
	// 当前用户已配置向量模型时自动写入本书绑定字段；未配置则留空跳过
	if llmCfg, cfgErr := l.svcCtx.LLMConfig.Load(l.ctx, in.UserId); cfgErr == nil && llmCfg.HasEmbedConfig() && llmCfg.EmbeddingDimension > 0 {
		novel.EmbeddingModel = llmCfg.EmbeddingModel
		novel.EmbeddingDim = int32(llmCfg.EmbeddingDimension)
	}
	if err := l.svcCtx.Repo.Novel.Create(l.ctx, novel); err != nil {
		return nil, err
	}
	return &pb.NovelResp{Novel: novelToPB(novel)}, nil
}
