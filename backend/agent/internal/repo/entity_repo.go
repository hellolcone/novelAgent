package repo

import (
	"context"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
	"novelagent/common/dberr"
)

// EntityRepo 封装 memory_entities 表的数据访问。
type EntityRepo struct {
	q *query.Query
}

func (r *EntityRepo) do(ctx context.Context) query.IMemoryEntityDo {
	return r.q.MemoryEntity.WithContext(ctx)
}

// ListByNovel 查询小说的结构化记忆实体列表，entityType 非空时按类型过滤；limit > 0 时限制返回条数。
func (r *EntityRepo) ListByNovel(ctx context.Context, novelID int64, entityType string, limit int) ([]*model.MemoryEntity, error) {
	e := r.q.MemoryEntity
	q := r.do(ctx).Where(e.NovelID.Eq(novelID))
	if entityType != "" {
		q = q.Where(e.Type.Eq(entityType))
	}
	q = q.Order(e.UpdatedAt.Desc(), e.ID.Asc())
	if limit > 0 {
		q = q.Limit(limit)
	}
	return q.Find()
}

// UpdateOwned 单条 SQL 校验归属权并原子更新记忆实体，避免 GORM Save() 在并发删除时误触发 INSERT 复活已删行。
func (r *EntityRepo) UpdateOwned(ctx context.Context, userID, novelID, entityID int64, name, dataJSON string) (*model.MemoryEntity, error) {
	if userID <= 0 || novelID <= 0 || entityID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	var ent model.MemoryEntity
	res := r.do(ctx).UnderlyingDB().Raw(
		`UPDATE memory_entities e
		 SET name = ?, data_json = ?, updated_at = now()
		 FROM novels n
		 WHERE e.id = ? AND e.novel_id = ? AND e.novel_id = n.id AND n.user_id = ?
		 RETURNING e.id, e.novel_id, e.type, e.name, e.data_json, e.updated_at`,
		name, dataJSON, entityID, novelID, userID,
	).Scan(&ent)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, dberr.ErrNotFound
	}
	return &ent, nil
}
