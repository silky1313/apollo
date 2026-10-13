package user

import (
	"context"
	"errors"
	"net/http"

	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/auth"
)

// ErrBadCredentials 登录失败，不区分用户名不存在和密码错误。
var ErrBadCredentials = apperr.New(http.StatusUnauthorized, "user.bad_credentials")

// dummyHash 让用户名不存在时也走一次哈希校验，登录耗时不暴露账号是否存在。
var dummyHash, _ = auth.HashPassword("apollo-dummy-password")

// Service 处理注册与登录校验，持久化交给 Repo。
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// Register 假定 username/password 已在 handler 层按 registerRequest 规则校验过。
func (s *Service) Register(ctx context.Context, username, password string) (*User, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, username, hash)
}

func (s *Service) Login(ctx context.Context, username, password string) (*User, error) {
	u, err := s.repo.GetByUsername(ctx, username)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	hash := dummyHash
	if u != nil {
		hash = u.PasswordHash
	}
	if !auth.CheckPassword(hash, password) || u == nil {
		return nil, ErrBadCredentials
	}
	return u, nil
}

func (s *Service) Get(ctx context.Context, id uint64) (*User, error) {
	return s.repo.GetByID(ctx, id)
}
