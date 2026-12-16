package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

type UserService struct {
	repo *dao.UserRepository
}

func NewUserService(repo *dao.UserRepository) *UserService {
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
		return nil, apperr.ErrUsernameTaken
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
		return nil, apperr.ErrBadCredentials
	}
	return userFromDAO(u), nil
}

func (s *UserService) Get(ctx context.Context, id uint64) (*dto.UserResult, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return userFromDAO(u), nil
}

func (s *UserService) ListUsernames(ctx context.Context, ids []uint64) (map[uint64]string, error) {
	users, err := s.repo.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]string, len(users))
	for _, u := range users {
		out[u.ID] = u.Username
	}
	return out, nil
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
