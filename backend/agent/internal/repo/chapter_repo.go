package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
	"novelagent/common/dberr"
)

// ChapterRepo 封装 chapters 表的数据访问与跨表事务。
type ChapterRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *ChapterRepo) do(ctx context.Context) query.IChapterDo {
	return r.q.Chapter.WithContext(ctx)
}

// findOwnedWithTx 在指定查询对象（普通连接或事务）内联合 novels 表校验归属权并加载章节。
func findOwnedChapter(ctx context.Context, q *query.Query, userID, chapterID int64) (*model.Chapter, error) {
	if userID <= 0 || chapterID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	c, n := q.Chapter, q.Novel
	ch, err := c.WithContext(ctx).
		Join(n, n.ID.EqCol(c.NovelID)).
		Where(c.ID.Eq(chapterID), n.UserID.Eq(userID)).
		First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return ch, err
}

// FindOwned 联合 novels 表校验归属权并加载指定章节。
func (r *ChapterRepo) FindOwned(ctx context.Context, userID, chapterID int64) (*model.Chapter, error) {
	return findOwnedChapter(ctx, r.q, userID, chapterID)
}

// FindByNovel 按小说 ID 和章节 ID 加载章节（供已校验归属的内部上下文组装使用）。
func (r *ChapterRepo) FindByNovel(ctx context.Context, novelID, chapterID int64) (*model.Chapter, error) {
	c := r.q.Chapter
	ch, err := r.do(ctx).
		Where(c.ID.Eq(chapterID), c.NovelID.Eq(novelID)).
		First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return ch, err
}

// FindContextByNovel 按小说 ID 和章节 ID 加载 RunAgent 上下文所需字段，
// 正文在 SQL 投影阶段通过 right(content, tailRunes+1) 仅截取末尾片段，避免把整章长正文传回应用内存。
// 多取 1 个字符供调用方精确判断是否发生截断；tailRunes <= 0 时不读取正文。
func (r *ChapterRepo) FindContextByNovel(ctx context.Context, novelID, chapterID int64, tailRunes int) (*model.Chapter, error) {
	if novelID <= 0 || chapterID <= 0 {
		return nil, dberr.ErrInvalidParam
	}
	var ch model.Chapter
	var res *gorm.DB
	if tailRunes > 0 {
		res = r.db.WithContext(ctx).Raw(
			`SELECT id, novel_id, seq, title, outline, right(content, ?) AS content
			 FROM chapters
			 WHERE id = ? AND novel_id = ?
			 LIMIT 1`,
			tailRunes+1, chapterID, novelID,
		).Scan(&ch)
	} else {
		res = r.db.WithContext(ctx).Raw(
			`SELECT id, novel_id, seq, title, outline
			 FROM chapters
			 WHERE id = ? AND novel_id = ?
			 LIMIT 1`,
			chapterID, novelID,
		).Scan(&ch)
	}
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, dberr.ErrNotFound
	}
	return &ch, nil
}

// ListSummaryByNovel 按 seq 升序返回章节目录（省略正文大字段 content）。
func (r *ChapterRepo) ListSummaryByNovel(ctx context.Context, novelID int64) ([]*model.Chapter, error) {
	c := r.q.Chapter
	return r.do(ctx).
		Select(c.ID, c.NovelID, c.Seq, c.Title, c.Outline, c.Summary, c.WordCount, c.UpdatedAt).
		Where(c.NovelID.Eq(novelID)).
		Order(c.Seq.Asc(), c.ID.Asc()).
		Find()
}

// ListIDsByNovel 按 seq 升序仅返回指定小说的全部章节 ID（供重建向量索引入队，避免把整书正文加载进内存）。
func (r *ChapterRepo) ListIDsByNovel(ctx context.Context, novelID int64) ([]int64, error) {
	c := r.q.Chapter
	var ids []int64
	err := r.do(ctx).
		Select(c.ID).
		Where(c.NovelID.Eq(novelID)).
		Order(c.Seq.Asc(), c.ID.Asc()).
		Pluck(c.ID, &ids)
	return ids, err
}

// CreateWithLock 在事务内对所属小说加 FOR UPDATE 行锁，校验归属、分配序号（若 ch.Seq<=0）、创建章节并刷新小说 updated_at。
func (r *ChapterRepo) CreateWithLock(ctx context.Context, userID int64, ch *model.Chapter) error {
	return runInTx(ctx, r.db, func(tx *query.Query) error {
		n, c := tx.Novel, tx.Chapter
		if _, err := n.WithContext(ctx).
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(n.ID.Eq(ch.NovelID), n.UserID.Eq(userID)).
			First(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return dberr.ErrNotFound
			}
			return err
		}

		if ch.Seq <= 0 {
			latest, err := c.WithContext(ctx).
				Select(c.Seq).
				Where(c.NovelID.Eq(ch.NovelID)).
				Order(c.Seq.Desc()).
				First()
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if latest != nil {
				ch.Seq = latest.Seq + 1
			} else {
				ch.Seq = 1
			}
		}

		now := time.Now()
		ch.CreatedAt = now
		ch.UpdatedAt = now
		if err := c.WithContext(ctx).Create(ch); err != nil {
			return err
		}

		_, err := n.WithContext(ctx).Where(n.ID.Eq(ch.NovelID)).Update(n.UpdatedAt, now)
		return err
	})
}

// UpdateOwned 在事务内通过单条 UPDATE ... FROM ... RETURNING 校验归属权并精准更新可编辑字段
// （省去先 SELECT 读出整章旧正文的开销，且不覆盖 summary），并同步刷新小说 updated_at。
func (r *ChapterRepo) UpdateOwned(ctx context.Context, userID, chapterID int64, title, outline, content string, wordCount int32) (*model.Chapter, error) {
	if userID <= 0 || chapterID <= 0 {
		return nil, dberr.ErrInvalidParam
	}

	now := time.Now()
	ch := &model.Chapter{
		Title:     title,
		Outline:   outline,
		Content:   content,
		WordCount: wordCount,
		UpdatedAt: now,
	}

	err := runInTx(ctx, r.db, func(tx *query.Query) error {
		// 严格遵循全局加锁顺序「novels → chapters → memory_chunks」：
		// 先锁并刷新归属小说的 updated_at，再更新目标章节，避免与 memory_repo 并发产生 AB-BA 死锁。
		var novelID int64
		novelRes := tx.Novel.WithContext(ctx).UnderlyingDB().Raw(
			`UPDATE novels n
			 SET updated_at = ?
			 FROM chapters c
			 WHERE c.id = ? AND c.novel_id = n.id AND n.user_id = ?
			 RETURNING n.id`,
			now, chapterID, userID,
		).Scan(&novelID)
		if novelRes.Error != nil {
			return novelRes.Error
		}
		if novelRes.RowsAffected == 0 || novelID == 0 {
			return dberr.ErrNotFound
		}

		var meta struct {
			ID        int64     `gorm:"column:id"`
			NovelID   int64     `gorm:"column:novel_id"`
			Seq       int32     `gorm:"column:seq"`
			Summary   string    `gorm:"column:summary"`
			CreatedAt time.Time `gorm:"column:created_at"`
		}
		res := tx.Chapter.WithContext(ctx).UnderlyingDB().Raw(
			`UPDATE chapters
			 SET title = ?, outline = ?, content = ?, word_count = ?, updated_at = ?
			 WHERE id = ? AND novel_id = ?
			 RETURNING id, novel_id, seq, summary, created_at`,
			title, outline, content, wordCount, now, chapterID, novelID,
		).Scan(&meta)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 || meta.ID == 0 {
			return dberr.ErrNotFound
		}

		ch.ID = meta.ID
		ch.NovelID = meta.NovelID
		ch.Seq = meta.Seq
		ch.Summary = meta.Summary
		ch.CreatedAt = meta.CreatedAt
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ch, nil
}

// UpdateSummary 精准回写章节摘要字段（不触碰正文/标题，避免覆盖并发编辑内容）。
func (r *ChapterRepo) UpdateSummary(ctx context.Context, chapterID int64, summary string) error {
	if chapterID <= 0 {
		return dberr.ErrInvalidParam
	}
	c := r.q.Chapter
	_, err := r.do(ctx).
		Where(c.ID.Eq(chapterID)).
		Update(c.Summary, summary)
	return err
}

// DeleteOwned 在事务内单条 SQL 校验归属权并删除章节行（仅返回 novel_id，不拉取整章大正文），
// 再清理 memory_chunks 关联切片；与 MemoryRepo.ReplaceChapter* 的锁顺序一致，防止并发同步“复活”记忆。
func (r *ChapterRepo) DeleteOwned(ctx context.Context, userID, chapterID int64) error {
	if userID <= 0 || chapterID <= 0 {
		return dberr.ErrInvalidParam
	}
	return runInTx(ctx, r.db, func(tx *query.Query) error {
		var novelID int64
		db := tx.Chapter.WithContext(ctx).UnderlyingDB()
		res := db.Raw(
			`DELETE FROM chapters c
			 USING novels n
			 WHERE c.id = ? AND c.novel_id = n.id AND n.user_id = ?
			 RETURNING c.novel_id`,
			chapterID, userID,
		).Scan(&novelID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return dberr.ErrNotFound
		}

		return db.Exec(
			"DELETE FROM memory_chunks WHERE novel_id = ? AND chapter_id = ?",
			novelID, chapterID,
		).Error
	})
}

// SearchByKeywords 在指定小说的章节标题、细纲、摘要与正文中做关键词 OR 兜底匹配。
func (r *ChapterRepo) SearchByKeywords(ctx context.Context, novelID int64, keywords []string, limit int) ([]*model.Chapter, error) {
	if len(keywords) == 0 {
		return nil, nil
	}
	conds := make([]string, 0, len(keywords))
	args := make([]any, 0, len(keywords)*4+1)
	args = append(args, novelID)
	for _, kw := range keywords {
		pat := "%" + EscapeLike(kw) + "%"
		conds = append(conds, `(title ILIKE ? ESCAPE '\' OR outline ILIKE ? ESCAPE '\' OR summary ILIKE ? ESCAPE '\' OR content ILIKE ? ESCAPE '\')`)
		args = append(args, pat, pat, pat, pat)
	}

	var chapters []*model.Chapter
	// 在 SQL 投影阶段直接截断大文本列（仅对 LIMIT 命中的少量行执行），避免把整章 10 万字正文传回应用内存
	err := r.db.WithContext(ctx).
		Select("id, novel_id, seq, title, left(outline, 300) AS outline, left(summary, 300) AS summary, left(content, 300) AS content").
		Where("novel_id = ? AND ("+strings.Join(conds, " OR ")+")", args...).
		Order("seq ASC").
		Limit(limit).
		Find(&chapters).Error
	return chapters, err
}
