package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/silky/apollo/server/internal/dao"
	"github.com/silky/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound   = apperr.New(http.StatusNotFound, "user.not_found")
	ErrUsernameTaken  = apperr.New(http.StatusConflict, "user.username_taken")
	ErrBadCredentials = apperr.New(http.StatusUnauthorized, "user.bad_credentials")
)

type User struct {
	ID       uint64
	Username string
}

type userRepository interface {
	Create(context.Context, string, string) (*dao.User, error)
	GetByUsername(context.Context, string) (*dao.User, error)
	GetByID(context.Context, uint64) (*dao.User, error)
}

type UserService struct {
	repo userRepository
}

func NewUserService(repo userRepository) *UserService {
	return &UserService{repo: repo}
}

// dummyHash 让用户名不存在时也走一次哈希校验，登录耗时不暴露账号是否存在。
var dummyHash, _ = hashPassword("apollo-dummy-password")

func (s *UserService) Register(ctx context.Context, username, password string) (*User, error) {
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	u, err := s.repo.Create(ctx, username, hash)
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, ErrUsernameTaken
	}
	if err != nil {
		return nil, err
	}
	return userFromDAO(u), nil
}

func (s *UserService) Login(ctx context.Context, username, password string) (*User, error) {
	u, err := s.repo.GetByUsername(ctx, username)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	hash := dummyHash
	if u != nil {
		hash = u.PasswordHash
	}
	if !checkPassword(hash, password) || u == nil {
		return nil, ErrBadCredentials
	}
	return userFromDAO(u), nil
}

func (s *UserService) Get(ctx context.Context, id uint64) (*User, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return userFromDAO(u), nil
}

func userFromDAO(u *dao.User) *User {
	return &User{ID: u.ID, Username: u.Username}
}
