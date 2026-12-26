// Command gen generates GORM models/queries for agent_svc from PostgreSQL.
// Run from backend/: go run ./agent/internal/gen   (or: make gen-model)
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/zeromicro/go-zero/core/conf"
	"gorm.io/driver/postgres"
	"gorm.io/gen"
	"gorm.io/gorm"
)

func main() {
	cfgFile := flag.String("f", "agent/etc/agent.yaml", "the config file")
	dsnFlag := flag.String("dsn", "", "optional postgres dsn override")
	flag.Parse()

	dsn := *dsnFlag
	if dsn == "" {
		var c struct {
			Postgres struct {
				DSN string
			}
		}
		conf.MustLoad(*cfgFile, &c, conf.UseEnv())
		dsn = c.Postgres.DSN
	}
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "postgres DSN is empty: check config file or pass -dsn")
		os.Exit(1)
	}

	db, err := gorm.Open(postgres.Open(dsn))
	if err != nil {
		panic(err)
	}

	g := gen.NewGenerator(gen.Config{
		OutPath:       "agent/internal/query",
		ModelPkgPath:  "agent/internal/model",
		Mode:          gen.WithDefaultQuery | gen.WithQueryInterface,
		FieldNullable: true,
	})
	g.UseDB(db)
	g.WithDataTypeMap(map[string]func(columnType gorm.ColumnType) string{
		"jsonb":  func(gorm.ColumnType) string { return "string" },
		"float4": func(gorm.ColumnType) string { return "float32" },
		"real":   func(gorm.ColumnType) string { return "float32" },
	})

	// 显式生成 agent_svc 下的 9 张常规业务表（memory_chunks 含 pgvector 列，由 repo/memory_repo.go 原生 SQL 处理）
	g.ApplyBasic(
		g.GenerateModel("novels"),
		g.GenerateModel("chapters"),
		g.GenerateModel("characters"),
		g.GenerateModel("pipeline_nodes"),
		g.GenerateModel("pipeline_presets"),
		g.GenerateModel("agent_runs"),
		g.GenerateModel("agent_run_steps"),
		g.GenerateModel("memory_entities"),
		g.GenerateModelAs("config_llm", "ConfigLLM"),
	)
	g.Execute()
}
