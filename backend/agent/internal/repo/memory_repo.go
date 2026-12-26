package repo

import (
	"context"
	"strings"

	pgvector "github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// MemoryChunkKind 表示 memory_chunks.kind 的记忆切片类型。
type MemoryChunkKind string

const (
	MemoryChunkKindSummary MemoryChunkKind = "summary" // 章节剧情摘要切片
	MemoryChunkKindChunk   MemoryChunkKind = "chunk"   // 章节正文自然段分块切片
)

// MemoryChunkRow 表示 memory_chunks 检索返回的单条记忆片段。
type MemoryChunkRow struct {
	ID        int64   `gorm:"column:id"`
	Kind      string  `gorm:"column:kind"`
	Content   string  `gorm:"column:content"`
	ChapterID int64   `gorm:"column:chapter_id"`
	Score     float32 `gorm:"column:score"`
}

// MemoryChunkInput 表示待批量写入 memory_chunks 的单条切片输入。
type MemoryChunkInput struct {
	Content   string
	Embedding []float32
}

// EmbeddingGuard 用于在写入非空向量前于事务内锁定 novels 行并复核模型/维度绑定，
// 防止切换模型重建记忆期间的在途后台任务将旧维度向量写回导致 pgvector 检索报错。
type EmbeddingGuard struct {
	Model string
	Dim   int
}

// MemoryRepo 封装 memory_chunks 表（pgvector 向量与关键词检索及章节切片同步）的原生 SQL 操作。
type MemoryRepo struct {
	db *gorm.DB
}

// SearchByVector 通过 pgvector 余弦相似度检索指定小说的记忆切片。
// 额外限定 vector_dims(embedding) = len(vec) 作为兜底防线，避免极端遗留脏数据触发 pgvector 维度异常。
func (r *MemoryRepo) SearchByVector(ctx context.Context, novelID int64, vec []float32, topK int) ([]MemoryChunkRow, error) {
	if len(vec) == 0 || topK <= 0 {
		return nil, nil
	}
	v := pgvector.NewVector(vec)
	var rows []MemoryChunkRow
	err := r.db.WithContext(ctx).Raw(
		`SELECT id, kind, content, chapter_id,
		        GREATEST(0, 1 - (embedding <=> ?))::real AS score
		 FROM memory_chunks
		 WHERE novel_id = ? AND embedding IS NOT NULL AND vector_dims(embedding) = ?
		 ORDER BY embedding <=> ? ASC
		 LIMIT ?`,
		v, novelID, len(vec), v, topK,
	).Scan(&rows).Error
	return rows, err
}

// SearchByKeywords 通过关键词 OR + ILIKE 降级检索指定小说的记忆切片。
func (r *MemoryRepo) SearchByKeywords(ctx context.Context, novelID int64, keywords []string, topK int) ([]MemoryChunkRow, error) {
	if len(keywords) == 0 {
		return nil, nil
	}
	conds := make([]string, 0, len(keywords))
	args := make([]any, 0, len(keywords)+2)
	args = append(args, novelID)
	for _, kw := range keywords {
		conds = append(conds, `content ILIKE ? ESCAPE '\'`)
		args = append(args, "%"+EscapeLike(kw)+"%")
	}
	args = append(args, topK)

	var rows []MemoryChunkRow
	sql := `SELECT id, kind, content, chapter_id, 0::real AS score
		 FROM memory_chunks
		 WHERE novel_id = ? AND (` + strings.Join(conds, " OR ") + `)
		 ORDER BY id DESC
		 LIMIT ?`
	err := r.db.WithContext(ctx).Raw(sql, args...).Scan(&rows).Error
	return rows, err
}

// novelEmbeddingMatchesForShare 在事务内对 novels 行加 FOR SHARE 锁并校验当前绑定的模型/维度与预期一致。
// 全局加锁顺序固定为「novels → chapters → memory_chunks」，与 ResetEmbeddingAndClearVectors / DeleteOwnedCascade 一致，避免死锁。
func novelEmbeddingMatchesForShare(tx *gorm.DB, novelID int64, guard EmbeddingGuard) (bool, error) {
	if guard.Model == "" || guard.Dim <= 0 {
		return false, nil
	}
	var cur struct {
		EmbeddingModel string `gorm:"column:embedding_model"`
		EmbeddingDim   int    `gorm:"column:embedding_dim"`
	}
	res := tx.Raw(
		"SELECT embedding_model, embedding_dim FROM novels WHERE id = ? FOR SHARE",
		novelID,
	).Scan(&cur)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	return cur.EmbeddingModel == guard.Model && cur.EmbeddingDim == guard.Dim, nil
}

// chapterExistsForShare 在当前事务内对目标章节行加 FOR KEY SHARE 锁并确认其仍存在。
// 与 ChapterRepo.DeleteOwned（先删 chapters 再删 memory_chunks）配合：
//   - 若删章先提交，此处查不到行，跳过插入，防止已删章节记忆“复活”；
//   - 若此处先拿到 FOR KEY SHARE 锁，删章会等待本事务提交后再清理 memory_chunks，不残留幽灵切片；
//   - FOR KEY SHARE 与更新正文的 FOR NO KEY UPDATE 完全兼容，不阻塞并发保存；
//   - 双方均按「novels → chapters → memory_chunks」的固定顺序加锁，彻底消除死锁。
func chapterExistsForShare(tx *gorm.DB, novelID, chapterID int64) (bool, error) {
	var exists int
	err := tx.Raw(
		"SELECT 1 FROM chapters WHERE id = ? AND novel_id = ? FOR KEY SHARE",
		chapterID, novelID,
	).Scan(&exists).Error
	if err != nil {
		return false, err
	}
	return exists == 1, nil
}

// ReplaceChapterSummary 在同一事务内先确认章节存在，再先删后插章节摘要切片。
// 当 vec 非空时，会先加锁复核 novels.embedding_model/dim 与 guard 一致；若期间已重置模型则自动降级为仅写纯文本，不写旧维度向量。
func (r *MemoryRepo) ReplaceChapterSummary(
	ctx context.Context,
	novelID, chapterID int64,
	content string,
	vec []float32,
	guard EmbeddingGuard,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		writeVec := len(vec) > 0
		if writeVec {
			matched, err := novelEmbeddingMatchesForShare(tx, novelID, guard)
			if err != nil {
				return err
			}
			if !matched || len(vec) != guard.Dim {
				writeVec = false
			}
		}

		exists, err := chapterExistsForShare(tx, novelID, chapterID)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}

		if err := tx.Exec(
			"DELETE FROM memory_chunks WHERE novel_id = ? AND chapter_id = ? AND kind = ?",
			novelID, chapterID, string(MemoryChunkKindSummary),
		).Error; err != nil {
			return err
		}

		if writeVec {
			return tx.Exec(
				`INSERT INTO memory_chunks (novel_id, chapter_id, kind, content, embedding)
				 VALUES (?, ?, ?, ?, ?)`,
				novelID, chapterID, string(MemoryChunkKindSummary), content, pgvector.NewVector(vec),
			).Error
		}
		return tx.Exec(
			`INSERT INTO memory_chunks (novel_id, chapter_id, kind, content)
			 VALUES (?, ?, ?, ?)`,
			novelID, chapterID, string(MemoryChunkKindSummary), content,
		).Error
	})
}

const memoryChunkInsertBatchSize = 50

// memoryChunkInsertRow 供 GORM CreateInBatches 批量写入 memory_chunks 使用（Embedding 为 nil 时自动写 SQL NULL）。
type memoryChunkInsertRow struct {
	NovelID   int64            `gorm:"column:novel_id"`
	ChapterID int64            `gorm:"column:chapter_id"`
	Kind      string           `gorm:"column:kind"`
	Content   string           `gorm:"column:content"`
	Embedding *pgvector.Vector `gorm:"column:embedding"`
}

func (memoryChunkInsertRow) TableName() string {
	return "memory_chunks"
}

// ReplaceChapterChunks 在同一事务内先确认章节存在，再先删后批量插入指定章节的全部正文分块（kind='chunk'）。
// 当存在非空向量时，会先加锁复核 novels 绑定与 guard 一致；若期间已切换模型则自动降级为仅写纯文本切片。
func (r *MemoryRepo) ReplaceChapterChunks(
	ctx context.Context,
	novelID, chapterID int64,
	chunks []MemoryChunkInput,
	guard EmbeddingGuard,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		hasVectors := false
		for _, item := range chunks {
			if len(item.Embedding) > 0 {
				hasVectors = true
				break
			}
		}
		allowVectors := hasVectors
		if hasVectors {
			matched, err := novelEmbeddingMatchesForShare(tx, novelID, guard)
			if err != nil {
				return err
			}
			if !matched {
				allowVectors = false
			}
		}

		exists, err := chapterExistsForShare(tx, novelID, chapterID)
		if err != nil {
			return err
		}
		if !exists {
			return nil
		}

		if err := tx.Exec(
			"DELETE FROM memory_chunks WHERE novel_id = ? AND chapter_id = ? AND kind = ?",
			novelID, chapterID, string(MemoryChunkKindChunk),
		).Error; err != nil {
			return err
		}

		if len(chunks) == 0 {
			return nil
		}

		rows := make([]memoryChunkInsertRow, len(chunks))
		for i, item := range chunks {
			row := memoryChunkInsertRow{
				NovelID:   novelID,
				ChapterID: chapterID,
				Kind:      string(MemoryChunkKindChunk),
				Content:   item.Content,
			}
			if allowVectors && len(item.Embedding) > 0 && len(item.Embedding) == guard.Dim {
				v := pgvector.NewVector(item.Embedding)
				row.Embedding = &v
			}
			rows[i] = row
		}
		return tx.CreateInBatches(rows, memoryChunkInsertBatchSize).Error
	})
}
