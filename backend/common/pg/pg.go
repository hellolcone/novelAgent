// Package pg builds the shared GORM connection (PostgreSQL via pgx driver).
package pg

import (
	"context"
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	pingTimeout           = 5 * time.Second
	defaultMaxOpenConns   = 20
	defaultMaxIdleConns   = 5
	defaultConnMaxLifeMin = 30
	defaultConnMaxIdleMin = 5
)

// Config 定义 PostgreSQL 连接与连接池配置（各 RPC 服务复用，连接池字段均带默认值）。
type Config struct {
	DSN                    string
	MaxOpenConns           int `json:",default=20"`
	MaxIdleConns           int `json:",default=5"`
	ConnMaxLifetimeMinutes int `json:",default=30"`
	ConnMaxIdleMinutes     int `json:",default=5"`
}

// New opens a GORM DB. The DSN carries search_path to pick the service schema.
func New(cfg Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		Logger:         newLogxLogger(200 * time.Millisecond),
		TranslateError: true, // unique violation -> gorm.ErrDuplicatedKey
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = defaultMaxOpenConns
	}
	maxIdle := cfg.MaxIdleConns
	if maxIdle <= 0 {
		maxIdle = defaultMaxIdleConns
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	lifeMin := cfg.ConnMaxLifetimeMinutes
	if lifeMin <= 0 {
		lifeMin = defaultConnMaxLifeMin
	}
	idleMin := cfg.ConnMaxIdleMinutes
	if idleMin <= 0 {
		idleMin = defaultConnMaxIdleMin
	}
	if idleMin > lifeMin {
		idleMin = lifeMin
	}

	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(time.Duration(lifeMin) * time.Minute)
	sqlDB.SetConnMaxIdleTime(time.Duration(idleMin) * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("postgres ping failed: %w", err)
	}
	return db, nil
}
