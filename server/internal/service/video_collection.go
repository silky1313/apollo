package service

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

const (
	maxVideoCollectionNameLen = 128
	maxVideoCollectionPathLen = 1024
)

var (
	ErrVideoCollectionNotFound    = apperr.New(http.StatusNotFound, "video_collection.not_found")
	ErrVideoCollectionNameTaken   = apperr.New(http.StatusConflict, "video_collection.name_taken")
	ErrVideoCollectionInvalidName = apperr.New(http.StatusBadRequest, "video_collection.invalid_name")
	ErrVideoCollectionInvalidPath = apperr.New(http.StatusBadRequest, "video_collection.invalid_path")
)

type videoCollectionRepository interface {
	List(context.Context) ([]dao.VideoCollection, error)
	Create(context.Context, string, string) (*dao.VideoCollection, error)
	Update(context.Context, uint64, string, string) (*dao.VideoCollection, error)
	Delete(context.Context, uint64) error
}

type videoViewHistoryDeleter interface {
	DeleteByVideoCollection(context.Context, uint64) error
}

type VideoCollectionService struct {
	repo         videoCollectionRepository
	history      videoViewHistoryDeleter
	transactions transactor
}

func NewVideoCollectionService(
	repo videoCollectionRepository,
	history videoViewHistoryDeleter,
	transactions transactor,
) *VideoCollectionService {
	return &VideoCollectionService{repo: repo, history: history, transactions: transactions}
}

func (s *VideoCollectionService) List(ctx context.Context) ([]dto.VideoCollectionResult, error) {
	items, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]dto.VideoCollectionResult, 0, len(items))
	for i := range items {
		out = append(out, videoCollectionFromDAO(&items[i]))
	}
	return out, nil
}

func (s *VideoCollectionService) Create(
	ctx context.Context,
	in dto.CreateVideoCollectionParams,
) (*dto.VideoCollectionResult, error) {
	name, path, err := normalizeVideoCollection(in.Name, in.Path)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.Create(ctx, name, path)
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, ErrVideoCollectionNameTaken
	}
	if err != nil {
		return nil, err
	}
	out := videoCollectionFromDAO(item)
	return &out, nil
}

func (s *VideoCollectionService) Update(
	ctx context.Context,
	id uint64,
	in dto.UpdateVideoCollectionParams,
) (*dto.VideoCollectionResult, error) {
	name, path, err := normalizeVideoCollection(in.Name, in.Path)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.Update(ctx, id, name, path)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, ErrVideoCollectionNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return nil, ErrVideoCollectionNameTaken
	case err != nil:
		return nil, err
	}
	out := videoCollectionFromDAO(item)
	return &out, nil
}

func (s *VideoCollectionService) Delete(ctx context.Context, id uint64) error {
	err := s.transactions.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := s.repo.Delete(txCtx, id); err != nil {
			return err
		}
		return s.history.DeleteByVideoCollection(txCtx, id)
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrVideoCollectionNotFound
	}
	return err
}

func normalizeVideoCollection(inputName, inputPath string) (string, string, error) {
	name := strings.TrimSpace(inputName)
	if name == "" || utf8.RuneCountInString(name) > maxVideoCollectionNameLen {
		return "", "", ErrVideoCollectionInvalidName
	}
	rawPath := strings.TrimSpace(inputPath)
	if rawPath == "" {
		return "", "", ErrVideoCollectionInvalidPath
	}
	path, err := filepath.Abs(filepath.Clean(rawPath))
	if err != nil || utf8.RuneCountInString(path) > maxVideoCollectionPathLen {
		return "", "", ErrVideoCollectionInvalidPath
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", "", ErrVideoCollectionInvalidPath
	}
	return name, path, nil
}

func videoCollectionFromDAO(item *dao.VideoCollection) dto.VideoCollectionResult {
	return dto.VideoCollectionResult{ID: item.ID, Name: item.Name, Path: item.Path}
}
