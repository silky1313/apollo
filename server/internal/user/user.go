package user

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/silky/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

var (
	ErrNotFound      = apperr.New(http.StatusNotFound, "user.not_found")
	ErrUsernameTaken = apperr.New(http.StatusConflict, "user.username_taken")
)

type User struct {
	ID           uint64 `gorm:"primaryKey"`
	Username     string
	PasswordHash string
	CreatedAt    time.Time `gorm:"<-:false"` // 由 MySQL 默认值生成
}

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) Create(ctx context.Context, username, passwordHash string) (*User, error) {
	u := User{Username: username, PasswordHash: passwordHash}
	if err := r.db.WithContext(ctx).Create(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	return r.GetByID(ctx, u.ID)
}

func (r *Repo) GetByUsername(ctx context.Context, username string) (*User, error) {
	return r.first(ctx, "username = ?", username)
}

func (r *Repo) GetByID(ctx context.Context, id uint64) (*User, error) {
	return r.first(ctx, "id = ?", id)
}

func (r *Repo) first(ctx context.Context, query string, args ...any) (*User, error) {
	var u User
	if err := r.db.WithContext(ctx).Where(query, args...).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}
