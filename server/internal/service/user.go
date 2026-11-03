package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound   = apperr.New(http.StatusNotFound, "user.not_found")
	ErrUsernameTaken  = apperr.New(http.StatusConflict, "user.username_taken")
	ErrBadCredentials = apperr.New(http.StatusUnauthorized, "user.bad_credentials")
)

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
// 还有这种操作？ai想到的，反正我没想到，但是也还算合理，保留吧
var dummyHash, _ = hashPassword("apollo-dummy-password")

func (s *UserService) Register(ctx context.Context, username, password string) (*dto.UserResult, error) {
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

func (s *UserService) Login(ctx context.Context, username, password string) (*dto.UserResult, error) {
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

func (s *UserService) Get(ctx context.Context, id uint64) (*dto.UserResult, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return userFromDAO(u), nil
}

func userFromDAO(u *dao.User) *dto.UserResult {
	return &dto.UserResult{ID: u.ID, Username: u.Username}
}

const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32
)

var b64 = base64.RawStdEncoding

func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

func checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}

	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
