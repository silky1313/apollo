package dao

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/silky1313/apollo/server/internal/config"
	gormclient "github.com/silky1313/apollo/server/internal/dao/gorm"
)

// repositories 在 Open 成功后注册，进程内复用同一组仓储。
type repositories struct {
	client           gormclient.Client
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
	client, err := gormclient.Open(ctx, cfg)
	if err != nil {
		return err
	}
	repos := &repositories{
		client:           client,
		transactions:     &transactor{client: client},
		users:            &userRepository{client: client},
		videoCollections: &videoCollectionRepository{client: client},
		videoViewHistory: &videoViewHistoryRepository{client: client},
	}
	if !gm.CompareAndSwap(nil, repos) {
		_ = client.Close()
		return errors.New("dao is already open")
	}
	return nil
}

func Close() error {
	s := gm.Swap(nil)
	if s == nil {
		return nil
	}
	return s.client.Close()
}
