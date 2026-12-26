// Package repo 封装 user_svc 的数据访问操作，对上层 logic 隐藏 GORM Gen 细节与底层错误映射。
package repo

import (
	"gorm.io/gorm"

	"novelagent/user/internal/query"
)

// Repos 聚合 user RPC 的全部仓库实例。
type Repos struct {
	User *UserRepo
}

// New 基于数据库连接构造 Repos。
func New(db *gorm.DB) *Repos {
	q := query.Use(db)
	return &Repos{
		User: &UserRepo{q: q},
	}
}
