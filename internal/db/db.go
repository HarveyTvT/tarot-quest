// Package db owns the bun *sql.DB / *bun.DB connection used by all
// internal modules. It also exposes the migration runner (in migrate.go).
package db

import (
	"database/sql"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/mysqldialect"
)

// New opens a bun.DB backed by MySQL. The DSN must be in the format
// understood by github.com/go-sql-driver/mysql, e.g.
//
//	user:pass@tcp(host:port)/dbname?parseTime=true&charset=utf8mb4
func New(dsn string) (*bun.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid mysql dsn: %w", err)
	}
	if !cfg.ParseTime {
		return nil, fmt.Errorf("mysql dsn must include parseTime=true")
	}

	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)

	bunDB := bun.NewDB(sqlDB, mysqldialect.New())
	return bunDB, nil
}
