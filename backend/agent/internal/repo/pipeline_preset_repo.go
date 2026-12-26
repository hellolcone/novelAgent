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

// PipelinePresetRepo 封装 pipeline_presets 表的纯数据访问与事务能力（不包含业务规则判断）。
type PipelinePresetRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *PipelinePresetRepo) do(ctx context.Context) query.IPipelinePresetDo {
	return r.q.PipelinePreset.WithContext(ctx)
}

// Transaction 在单个数据库事务内执行回调，向回调注入绑定该事务的 PipelinePresetRepo 实例。
func (r *PipelinePresetRepo) Transaction(ctx context.Context, fn func(txRepo *PipelinePresetRepo) error) error {
	return runInTx(ctx, r.db, func(tx *query.Query) error {
		return fn(&PipelinePresetRepo{db: r.db, q: tx})
	})
}

// ListByUserIDs 按 user_id、sort_order、id 升序查询指定 user_id 集合下的全部管道方案行。
func (r *PipelinePresetRepo) ListByUserIDs(ctx context.Context, userIDs ...int64) ([]*model.PipelinePreset, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	pp := r.q.PipelinePreset
	return r.do(ctx).
		Where(pp.UserID.In(userIDs...)).
		Order(pp.UserID.Asc(), pp.SortOrder.Asc(), pp.ID.Asc()).
		Find()
}

// FindVisibleByID 查询对当前用户可见的指定方案（系统内置 user_id=0 或用户私有）；不存在返回 dberr.ErrNotFound。
func (r *PipelinePresetRepo) FindVisibleByID(ctx context.Context, userID, id int64) (*model.PipelinePreset, error) {
	if userID <= 0 || id <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	pp := r.q.PipelinePreset
	row, err := r.do(ctx).
		Where(pp.ID.Eq(id), pp.UserID.In(0, userID)).
		First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return row, err
}

// Create 插入一条新的管道方案记录。
func (r *PipelinePresetRepo) Create(ctx context.Context, preset *model.PipelinePreset) error {
	if preset == nil || preset.UserID <= 0 {
		return dberr.ErrInvalidParam
	}
	return r.do(ctx).Create(preset)
}

// UpdateFields 更新当前用户指定方案的可编辑字段。
func (r *PipelinePresetRepo) UpdateFields(ctx context.Context, userID, id int64, name, desc, mode, nodeKeysJSON string) error {
	if userID <= 0 || id <= 0 {
		return dberr.ErrInvalidParam
	}
	pp := r.q.PipelinePreset
	info, err := r.do(ctx).
		Where(pp.ID.Eq(id), pp.UserID.Eq(userID)).
		UpdateSimple(
			pp.Name.Value(name),
			pp.Description.Value(desc),
			pp.Mode.Value(mode),
			pp.NodeKeys.Value(nodeKeysJSON),
		)
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}

// UpsertBuiltinOverride 写入或更新用户对内置方案的覆写记录，并回填最新字段。
func (r *PipelinePresetRepo) UpsertBuiltinOverride(ctx context.Context, override *model.PipelinePreset, updateCols []string) error {
	if override == nil || override.UserID <= 0 || override.PresetKey == "" {
		return dberr.ErrInvalidParam
	}
	return r.do(ctx).Clauses(
		clause.Returning{},
		clause.OnConflict{
			Columns:     []clause.Column{{Name: "user_id"}, {Name: "preset_key"}},
			TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "preset_key <> ''"}}},
			DoUpdates:   clause.AssignmentColumns(updateCols),
		},
	).Create(override)
}

// ClearDefaultByUser 清除当前用户现有的默认方案标记。
func (r *PipelinePresetRepo) ClearDefaultByUser(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return dberr.ErrInvalidParam
	}
	pp := r.q.PipelinePreset
	_, err := r.do(ctx).
		Where(pp.UserID.Eq(userID), pp.IsDefault.Is(true)).
		UpdateSimple(pp.IsDefault.Value(false))
	return err
}

// SetDefaultByID 将当前用户的指定方案标记为默认。
func (r *PipelinePresetRepo) SetDefaultByID(ctx context.Context, userID, id int64) error {
	if userID <= 0 || id <= 0 {
		return dberr.ErrInvalidParam
	}
	pp := r.q.PipelinePreset
	info, err := r.do(ctx).
		Where(pp.ID.Eq(id), pp.UserID.Eq(userID)).
		UpdateSimple(pp.IsDefault.Value(true))
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}

// DeleteByID 物理删除当前用户的非内置管道方案；未命中返回 dberr.ErrNotFound。
func (r *PipelinePresetRepo) DeleteByID(ctx context.Context, userID, id int64) error {
	if userID <= 0 || id <= 0 {
		return dberr.ErrInvalidParam
	}
	pp := r.q.PipelinePreset
	info, err := r.do(ctx).
		Where(pp.ID.Eq(id), pp.UserID.Eq(userID), pp.Builtin.Is(false)).
		Delete()
	if err != nil {
		return err
	}
	if info.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}
