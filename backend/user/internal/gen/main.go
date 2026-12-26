// Command gen generates GORM models/queries for user_svc from PostgreSQL.
// Run from backend/: go run ./user/internal/gen   (or: make gen-model)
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
	cfgFile := flag.String("f", "user/etc/user.yaml", "the config file")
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
		OutPath:       "user/internal/query",
		ModelPkgPath:  "user/internal/model",
		Mode:          gen.WithDefaultQuery | gen.WithQueryInterface,
		FieldNullable: true,
	})
	g.UseDB(db)
	g.ApplyBasic(g.GenerateAllTable()...)
	g.Execute()
}
