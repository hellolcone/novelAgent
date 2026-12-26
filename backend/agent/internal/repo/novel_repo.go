package repo

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
	"novelagent/common/dberr"
)

// NovelRepo 封装 novels 表的数据访问。
type NovelRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *NovelRepo) do(ctx context.Context) query.INovelDo {
	return r.q.Novel.WithContext(ctx)
}

// FindOwned 校验指定小说存在且归属于当前用户，未找到返回 dberr.ErrNotFound。
func (r *NovelRepo) FindOwned(ctx context.Context, userID, novelID int64) (*model.Novel, error) {
	if userID <= 0 || novelID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	n := r.q.Novel
	row, err := r.do(ctx).
		Where(n.ID.Eq(novelID), n.UserID.Eq(userID)).
		First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return row, err
}

// ListByUser 按 updated_at 倒序分页查询用户的小说列表及总数。
func (r *NovelRepo) ListByUser(ctx context.Context, userID int64, page, pageSize int32) ([]*model.Novel, int64, error) {
	if userID <= 0 || page < 1 || pageSize <= 0 {
		return nil, 0, dberr.ErrInvalidParam
	}
	n := r.q.Novel
	offset := int(int64(page-1) * int64(pageSize))
	return r.do(ctx).
		Where(n.UserID.Eq(userID)).
		Order(n.UpdatedAt.Desc(), n.ID.Desc()).
		FindByPage(offset, int(pageSize))
}

// Create 插入新小说。
func (r *NovelRepo) Create(ctx context.Context, novel *model.Novel) error {
	return r.do(ctx).Create(novel)
}

// UpdateOwned 单条 SQL 校验归属权并精准更新可编辑字段（不触碰 created_at / embedding_model / embedding_dim），
// 通过 PostgreSQL RETURNING 返回更新后的完整小说记录。
func (r *NovelRepo) UpdateOwned(ctx context.Context, userID, novelID int64, title, genre, synopsis, worldSetting, styleGuide string) (*model.Novel, error) {
	if userID <= 0 || novelID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	novel := &model.Novel{
		Title:        title,
		Genre:        genre,
		Synopsis:     synopsis,
		WorldSetting: worldSetting,
		StyleGuide:   styleGuide,
		UpdatedAt:    time.Now(),
	}
	res := r.do(ctx).UnderlyingDB().
		Model(novel).
		Clauses(clause.Returning{}).
		Where("id = ? AND user_id = ?", novelID, userID).
		Select("title", "genre", "synopsis", "world_setting", "style_guide", "updated_at").
		Updates(novel)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, dberr.ErrNotFound
	}
	return novel, nil
}

// FindByID 按主键查询小说（供内部后台任务读取向量绑定元数据）。
func (r *NovelRepo) FindByID(ctx context.Context, novelID int64) (*model.Novel, error) {
	if novelID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	n := r.q.Novel
	row, err := r.do(ctx).Where(n.ID.Eq(novelID)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return row, err
}

// BindEmbeddingIfEmpty 在小说尚未绑定向量模型（embedding_model='' 或 embedding_dim<=0）时原子写入绑定信息。
func (r *NovelRepo) BindEmbeddingIfEmpty(ctx context.Context, novelID int64, modelName string, dim int32) (bool, error) {
	if novelID <= 0 || modelName == "" || dim <= 0 {
		return false, nil
	}
	n := r.q.Novel
	info, err := r.do(ctx).
		Where(n.ID.Eq(novelID)).
		Where(r.do(ctx).Where(n.EmbeddingModel.Eq("")).Or(n.EmbeddingDim.Lte(0))).
		UpdateSimple(
			n.EmbeddingModel.Value(modelName),
			n.EmbeddingDim.Value(dim),
		)
	if err != nil {
		return false, err
	}
	return info.RowsAffected > 0, nil
}

// ResetEmbeddingAndClearVectors 在同一事务内校验归属权、覆盖小说向量模型/维度绑定并清空本书旧向量（保留纯文本切片）。
func (r *NovelRepo) ResetEmbeddingAndClearVectors(ctx context.Context, userID, novelID int64, modelName string, dim int32) error {
	if userID <= 0 || novelID <= 0 {
		return dberr.ErrInvalidParam
	}
	return runInTx(ctx, r.db, func(tx *query.Query) error {
		n := tx.Novel
		info, err := n.WithContext(ctx).
			Where(n.ID.Eq(novelID), n.UserID.Eq(userID)).
			UpdateSimple(
				n.EmbeddingModel.Value(modelName),
				n.EmbeddingDim.Value(dim),
			)
		if err != nil {
			return err
		}
		if info.RowsAffected == 0 {
			return dberr.ErrNotFound
		}
		return n.WithContext(ctx).UnderlyingDB().Exec(
			"UPDATE memory_chunks SET embedding = NULL WHERE novel_id = ?",
			novelID,
		).Error
	})
}

// DeleteOwnedCascade 删除当前用户拥有的指定小说（关联的 chapters / characters / agent_runs / memory_* 由数据库外键 ON DELETE CASCADE 自动级联清理）。
func (r *NovelRepo) DeleteOwnedCascade(ctx context.Context, userID, novelID int64) error {
	if userID <= 0 || novelID <= 0 {
		return dberr.ErrInvalidParam
	}
	n := r.q.Novel
	info, err := r.do(ctx).
		Where(n.ID.Eq(novelID), n.UserID.Eq(userID)).
		Delete()
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}
