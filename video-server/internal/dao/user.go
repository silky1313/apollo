package dao

import (
	"context"
	"time"

	gormclient "github.com/silky1313/apollo/video-server/internal/dao/gorm"
)

type User struct {
	ID           uint64 `gorm:"primaryKey"`
	Username     string
	PasswordHash string
	CreatedAt    time.Time `gorm:"<-:false"` // 由 MySQL 默认值生成
}

type UserRepository struct {
	client gormclient.Client
}

func (r *UserRepository) Create(ctx context.Context, username, passwordHash string) (*User, error) {
	u := User{Username: username, PasswordHash: passwordHash}
	if err := r.client.DB(ctx).Create(&u).Error; err != nil {
		return nil, err
	}
	return r.GetByID(ctx, u.ID)
}

func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*User, error) {
	return r.first(ctx, "username = ?", username)
}

func (r *UserRepository) GetByID(ctx context.Context, id uint64) (*User, error) {
	return r.first(ctx, "id = ?", id)
}

// 空 id 不查库，IN () 在 MySQL 里非法。
func (r *UserRepository) ListByIDs(ctx context.Context, ids []uint64) ([]User, error) {
	if len(ids) == 0 {
		return []User{}, nil
	}
	var out []User
	if err := r.client.DB(ctx).Where("id IN ?", ids).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *UserRepository) first(ctx context.Context, query string, args ...any) (*User, error) {
	var u User
	if err := r.client.DB(ctx).Where(query, args...).Take(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
