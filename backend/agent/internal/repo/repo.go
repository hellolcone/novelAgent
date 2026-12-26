// Package repo 封装 agent_svc 的全部数据访问操作（基于 GORM Gen 与 pgvector 原生 SQL），
// 对上层 logic 隐藏 ORM、事务、行锁与底层错误映射细节。
package repo

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"novelagent/agent/internal/query"
)

// Repos 聚合 agent RPC 的全部仓库实例。
type Repos struct {
	Novel     *NovelRepo
	Chapter   *ChapterRepo
	Character *CharacterRepo
	PipelineNode   *PipelineNodeRepo
	PipelinePreset *PipelinePresetRepo
	Entity    *EntityRepo
	LLMConfig *LLMConfigRepo
	AgentRun  *AgentRunRepo
	Memory    *MemoryRepo
}

// New 基于数据库连接构造 Repos。
func New(db *gorm.DB) *Repos {
	q := query.Use(db)
	return &Repos{
		Novel:     &NovelRepo{db: db, q: q},
		Chapter:   &ChapterRepo{db: db, q: q},
		Character: &CharacterRepo{q: q},
		PipelineNode:   &PipelineNodeRepo{q: q},
		PipelinePreset: &PipelinePresetRepo{db: db, q: q},
		Entity:    &EntityRepo{q: q},
		LLMConfig: &LLMConfigRepo{q: q},
		AgentRun:  &AgentRunRepo{q: q},
		Memory:    &MemoryRepo{db: db},
	}
}

// runInTx 在携带请求 ctx 的数据库事务内执行 GORM Gen 操作，确保 BEGIN / COMMIT 同样响应取消与超时。
func runInTx(ctx context.Context, db *gorm.DB, fn func(tx *query.Query) error) error {
	return db.WithContext(ctx).Transaction(func(txDB *gorm.DB) error {
		return fn(query.Use(txDB))
	})
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// EscapeLike 转义 PostgreSQL LIKE/ILIKE 中的通配符，防止用户输入 % / _ / \ 干扰匹配。
func EscapeLike(s string) string {
	return likeEscaper.Replace(s)
}
