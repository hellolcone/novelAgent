package repo

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
	"novelagent/common/dberr"
)

// LLMConfigRepo 封装 config_llm 表的数据访问。
type LLMConfigRepo struct {
	q *query.Query
}

func (r *LLMConfigRepo) do(ctx context.Context) query.IConfigLLMDo {
	return r.q.ConfigLLM.WithContext(ctx)
}

// FindByUser 按用户 ID 查询大模型配置；不存在时返回 dberr.ErrNotFound。
func (r *LLMConfigRepo) FindByUser(ctx context.Context, userID int64) (*model.ConfigLLM, error) {
	c := r.q.ConfigLLM
	rec, err := r.do(ctx).Where(c.UserID.Eq(userID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return rec, err
}

// Upsert 按 user_id 原子新增或更新用户大模型配置：
// 由 PostgreSQL 单点时钟（DEFAULT now() / clock_timestamp()）统一生成 updated_at，
// 并通过 RETURNING 将数据库真实写入的 created_at / updated_at 回填到 rec，避免多实例时钟偏移导致缓存版本号错乱。
func (r *LLMConfigRepo) Upsert(ctx context.Context, rec *model.ConfigLLM) error {
	return r.do(ctx).UnderlyingDB().
		Clauses(
			clause.Returning{},
			clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}},
				DoUpdates: clause.Assignments(map[string]any{
					"preset":              rec.Preset,
					"base_url":            rec.BaseURL,
					"api_key_enc":         rec.APIKeyEnc,
					"chat_model":          rec.ChatModel,
					"embedding_model":     rec.EmbeddingModel,
					"embedding_dimension": rec.EmbeddingDimension,
					"temperature":         rec.Temperature,
					"top_p":               rec.TopP,
					"max_tokens":          rec.MaxTokens,
					"updated_at":          gorm.Expr("clock_timestamp()"),
				}),
			},
		).
		Omit("created_at", "updated_at").
		Create(rec).Error
}
