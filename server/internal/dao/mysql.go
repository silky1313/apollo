package dao

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/silky1313/apollo/server/internal/config"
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

// repositories 在 Open 成功后注册，进程内复用同一组仓储。
type repositories struct {
	db               *gorm.DB
	transactions     *transactor
	users            *userRepository
	videoCollections *videoCollectionRepository
	videoViewHistory *videoViewHistoryRepository
}

var gm atomic.Pointer[repositories]

func UserRepository() *userRepository {
	if s := gm.Load(); s != nil {
		return s.users
	}
	return nil
}

func Transactor() *transactor {
	if s := gm.Load(); s != nil {
		return s.transactions
	}
	return nil
}

func VideoViewHistoryRepository() *videoViewHistoryRepository {
	if s := gm.Load(); s != nil {
		return s.videoViewHistory
	}
	return nil
}

func VideoCollectionRepository() *videoCollectionRepository {
	if s := gm.Load(); s != nil {
		return s.videoCollections
	}
	return nil
}

// Open 连接 MySQL 并注册仓储。数据库迁移由 Flyway 负责，进程内只调用一次。
func Open(ctx context.Context, cfg config.MySQLConfig) error {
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
		return fmt.Errorf("connect mysql %s: %w", dsn.Addr, err)
	}
	db, err := gdb.DB()
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifeTime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("connect mysql %s: %w", dsn.Addr, err)
	}
	gm.Store(&repositories{
		db:               gdb,
		transactions:     &transactor{db: gdb},
		users:            &userRepository{db: gdb},
		videoCollections: &videoCollectionRepository{db: gdb},
		videoViewHistory: &videoViewHistoryRepository{db: gdb},
	})
	return nil
}

func Close() error {
	s := gm.Swap(nil)
	if s == nil {
		return nil
	}
	db, err := s.db.DB()
	if err != nil {
		return err
	}
	return db.Close()
}
