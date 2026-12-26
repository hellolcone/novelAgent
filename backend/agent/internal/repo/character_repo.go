package repo

import (
	"context"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
	"novelagent/common/dberr"
)

// CharacterRepo 封装 characters 表的数据访问。
type CharacterRepo struct {
	q *query.Query
}

func (r *CharacterRepo) do(ctx context.Context) query.ICharacterDo {
	return r.q.Character.WithContext(ctx)
}

// ListByNovel 按创建顺序查询小说的人物卡列表；limit > 0 时限制返回条数。
func (r *CharacterRepo) ListByNovel(ctx context.Context, novelID int64, limit int) ([]*model.Character, error) {
	ch := r.q.Character
	q := r.do(ctx).Where(ch.NovelID.Eq(novelID)).Order(ch.ID.Asc())
	if limit > 0 {
		q = q.Limit(limit)
	}
	return q.Find()
}

// Create 插入新人物卡。
func (r *CharacterRepo) Create(ctx context.Context, ch *model.Character) error {
	return r.do(ctx).Create(ch)
}

// UpdateOwned 单条 SQL 校验归属权并原子更新人物姓名、小传与说话风格；不存在或无权限时返回 dberr.ErrNotFound。
func (r *CharacterRepo) UpdateOwned(ctx context.Context, userID, characterID int64, name, profile, speakingStyle string) (*model.Character, error) {
	if userID <= 0 || characterID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	var ch model.Character
	res := r.do(ctx).UnderlyingDB().Raw(
		`UPDATE characters c
		 SET name = ?, profile = ?, speaking_style = ?, updated_at = now()
		 FROM novels n
		 WHERE c.id = ? AND c.novel_id = n.id AND n.user_id = ?
		 RETURNING c.id, c.novel_id, c.name, c.profile, c.speaking_style, c.state_json, c.created_at, c.updated_at`,
		name, profile, speakingStyle, characterID, userID,
	).Scan(&ch)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, dberr.ErrNotFound
	}
	return &ch, nil
}

// DeleteOwned 单条 SQL 校验归属权并原子删除人物卡；不存在或无权限时返回 dberr.ErrNotFound。
func (r *CharacterRepo) DeleteOwned(ctx context.Context, userID, characterID int64) error {
	if userID <= 0 || characterID <= 0 {
		return dberr.ErrInvalidParam
	}
	res := r.do(ctx).UnderlyingDB().Exec(
		`DELETE FROM characters c
		 USING novels n
		 WHERE c.id = ? AND c.novel_id = n.id AND n.user_id = ?`,
		characterID, userID,
	)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return dberr.ErrNotFound
	}
	return nil
}
