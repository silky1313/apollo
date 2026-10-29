package dao

import (
	"context"
	"time"

	"gorm.io/gorm"
)

type User struct {
	ID           uint64 `gorm:"primaryKey"`
	Username     string
	PasswordHash string
	CreatedAt    time.Time `gorm:"<-:false"` // 由 MySQL 默认值生成
}

type userRepository struct {
	db *gorm.DB
}

func (r *userRepository) Create(ctx context.Context, username, passwordHash string) (*User, error) {
	u := User{Username: username, PasswordHash: passwordHash}
	if err := r.db.WithContext(ctx).Create(&u).Error; err != nil {
		return nil, err
	}
	return r.GetByID(ctx, u.ID)
}

func (r *userRepository) GetByUsername(ctx context.Context, username string) (*User, error) {
	return r.first(ctx, "username = ?", username)
}

func (r *userRepository) GetByID(ctx context.Context, id uint64) (*User, error) {
	return r.first(ctx, "id = ?", id)
}

func (r *userRepository) first(ctx context.Context, query string, args ...any) (*User, error) {
	var u User
	if err := r.db.WithContext(ctx).Where(query, args...).Take(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}
