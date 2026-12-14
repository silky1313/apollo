package dao

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/silky1313/apollo/video-server/internal/config"
	gormclient "github.com/silky1313/apollo/video-server/internal/dao/gorm"
	"gorm.io/gorm"
)

// repositories 在 Open 成功后注册，进程内复用同一组仓储。
type repositories struct {
	client           gormclient.Client
	users            *UserRepository
	videoCollections *VideoCollectionRepository
	videoViewHistory *VideoViewHistoryRepository
	userMemories     *UserMemoryRepository
	mediaInfo        *MediaInfoRepository
}

var gm atomic.Pointer[repositories]

func GetUserRepository() *UserRepository {
	if s := gm.Load(); s != nil {
		return s.users
	}
	return nil
}

func GetVideoViewHistoryRepository() *VideoViewHistoryRepository {
	if s := gm.Load(); s != nil {
		return s.videoViewHistory
	}
	return nil
}

func GetUserMemoryRepository() *UserMemoryRepository {
	if s := gm.Load(); s != nil {
		return s.userMemories
	}
	return nil
}

func GetVideoCollectionRepository() *VideoCollectionRepository {
	if s := gm.Load(); s != nil {
		return s.videoCollections
	}
	return nil
}

func GetMediaInfoRepository() *MediaInfoRepository {
	if s := gm.Load(); s != nil {
		return s.mediaInfo
	}
	return nil
}

func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

// Transaction 开启事务。
func Transaction(ctx context.Context, fn func(context.Context) error) error {
	s := gm.Load()
	if s == nil {
		return errors.New("db client not init")
	}
	return s.client.Transaction(ctx, fn)
}

// Open 连接 MySQL 并注册仓储。数据库迁移由 Flyway 负责，进程内只调用一次。
func Open(ctx context.Context, cfg config.MySQLConfig) error {
	client, err := gormclient.Open(ctx, cfg)
	if err != nil {
		return err
	}
	repos := &repositories{
		client:           client,
		users:            &UserRepository{client: client},
		videoCollections: &VideoCollectionRepository{client: client},
		videoViewHistory: &VideoViewHistoryRepository{client: client},
		userMemories:     &UserMemoryRepository{client: client},
		mediaInfo:        &MediaInfoRepository{client: client},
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
