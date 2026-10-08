package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
	"github.com/silky/apollo/server/internal/config"
	"github.com/sirupsen/logrus"
)

func Open(ctx context.Context, cfg config.MySQLConfig) (*sql.DB, error) {
	dsn := mysql.NewConfig()
	dsn.User = cfg.User
	dsn.Passwd = cfg.Password
	dsn.Net = "tcp"
	dsn.Addr = cfg.Host + ":" + cfg.Port
	dsn.DBName = cfg.Database
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.Params = map[string]string{"charset": "utf8mb4"}

	db, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect mysql %s: %w", dsn.Addr, err)
	}
	if err := migrate(ctx, db, cfg.MigrationsDir); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// 已发布的迁移文件不可修改，表结构变更一律新增 YYYYMMDDNN_xxx.sql（日期 + 当天序号）。
func migrate(ctx context.Context, db *sql.DB, dir string) error {
	p, err := goose.NewProvider(goose.DialectMySQL, db, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("load migrations from %s: %w", dir, err)
	}
	results, err := p.Up(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	for _, r := range results {
		logrus.WithFields(logrus.Fields{
			"version":  r.Source.Version,
			"duration": r.Duration,
		}).Info("migration applied")
	}
	ver, err := p.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	logrus.WithField("version", ver).Info("schema up to date")
	return nil
}
