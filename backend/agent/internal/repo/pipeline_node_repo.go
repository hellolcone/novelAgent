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

// PipelineNodeRepo 封装 pipeline_nodes 表的纯数据访问操作（不包含业务合并与默认规则）。
type PipelineNodeRepo struct {
	q *query.Query
}

func (r *PipelineNodeRepo) do(ctx context.Context) query.IPipelineNodeDo {
	return r.q.PipelineNode.WithContext(ctx)
}

// ListByUserIDs 按 user_id、sort_order、id 升序查询指定 user_id 集合下的全部节点行。
func (r *PipelineNodeRepo) ListByUserIDs(ctx context.Context, userIDs ...int64) ([]*model.PipelineNode, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	pn := r.q.PipelineNode
	return r.do(ctx).
		Where(pn.UserID.In(userIDs...)).
		Order(pn.UserID.Asc(), pn.SortOrder.Asc(), pn.ID.Asc()).
		Find()
}

// FindByUserAndKey 按 (user_id, key) 查询单条节点记录；不存在返回 dberr.ErrNotFound。
func (r *PipelineNodeRepo) FindByUserAndKey(ctx context.Context, userID int64, key string) (*model.PipelineNode, error) {
	pn := r.q.PipelineNode
	row, err := r.do(ctx).
		Where(pn.UserID.Eq(userID), pn.Key.Eq(key)).
		First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return row, err
}

// Upsert 按 (user_id, key) 原子插入或更新节点记录。
func (r *PipelineNodeRepo) Upsert(ctx context.Context, node *model.PipelineNode) error {
	if node == nil || node.UserID <= 0 {
		return dberr.ErrInvalidParam
	}
	return r.do(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "en_name", "short_desc", "system_prompt", "model", "builtin", "sort_order", "updated_at",
		}),
	}).Create(node)
}

// DeleteByUserAndKey 按 (user_id, key) 物理删除用户的非内置节点；未命中返回 dberr.ErrNotFound。
func (r *PipelineNodeRepo) DeleteByUserAndKey(ctx context.Context, userID int64, key string) error {
	if userID <= 0 || key == "" {
		return dberr.ErrInvalidParam
	}
	pn := r.q.PipelineNode
	info, err := r.do(ctx).
		Where(pn.UserID.Eq(userID), pn.Key.Eq(key), pn.Builtin.Is(false)).
		Delete()
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}
