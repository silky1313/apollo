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
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var logLevels = map[string]logger.LogLevel{
	"silent": logger.Silent,
	"error":  logger.Error,
	"warn":   logger.Warn,
	"info":   logger.Info,
}

// Open 连接 MySQL 并执行迁移；表结构只由 goose 管理，不使用 AutoMigrate。
func Open(ctx context.Context, cfg config.MySQLConfig) (*gorm.DB, error) {
	dsn := mysql.NewConfig()
	dsn.User = cfg.User
	dsn.Passwd = cfg.Password
	dsn.Net = "tcp"
	dsn.Addr = cfg.Host + ":" + cfg.Port
	dsn.DBName = cfg.Database
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	// CURRENT_TIMESTAMP 写 DATETIME 时按会话时区取值，必须与 Loc 一致。
	dsn.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}

	gdb, err := gorm.Open(gormmysql.New(gormmysql.Config{
		DSNConfig: dsn,
		// 不在初始化时查版本，否则库不可达时会绕过 ctx 超时卡住启动。
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		// 把 1062 等驱动错误转成 gorm.ErrDuplicatedKey，repo 不依赖具体驱动。
		TranslateError:         true,
		SkipDefaultTransaction: true,
		DisableAutomaticPing:   true,
		Logger: logger.New(logrus.StandardLogger(), logger.Config{
			SlowThreshold:             cfg.SlowThreshold,
			LogLevel:                  logLevels[cfg.LogLevel],
			IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("connect mysql %s: %w", dsn.Addr, err)
	}
	db, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifeTime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect mysql %s: %w", dsn.Addr, err)
	}
	if err := migrate(ctx, db, cfg.MigrationsDir); err != nil {
		db.Close()
		return nil, err
	}
	return gdb, nil
}

func Close(gdb *gorm.DB) error {
	db, err := gdb.DB()
	if err != nil {
		return err
	}
	return db.Close()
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
