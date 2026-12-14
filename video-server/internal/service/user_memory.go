package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
)

const maxUserMemoryContentRunes = 200

var userMemoryTopicPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type UserMemoryService struct {
	repo *dao.UserMemoryRepository
}

func NewUserMemoryService(repo *dao.UserMemoryRepository) *UserMemoryService {
	return &UserMemoryService{repo: repo}
}

func (s *UserMemoryService) List(ctx context.Context, userID uint64) ([]dto.UserMemoryResult, error) {
	if userID == 0 {
		return nil, apperr.ErrInvalidParams
	}
	recs, err := s.repo.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.UserMemoryResult, 0, len(recs))
	for i := range recs {
		out = append(out, dto.UserMemoryResult{
			Topic:   recs[i].Topic,
			Content: recs[i].Content,
		})
	}
	return out, nil
}

func (s *UserMemoryService) Save(ctx context.Context, in dto.SaveUserMemoryParams) ([]dto.UserMemoryResult, error) {
	if err := validateUserMemory(in); err != nil {
		return nil, err
	}
	if err := s.repo.Upsert(ctx, dao.UserMemory{
		UserID:  in.UserID,
		Topic:   in.Topic,
		Content: in.Content,
	}); err != nil {
		return nil, err
	}
	return s.List(ctx, in.UserID)
}

func (s *UserMemoryService) Delete(ctx context.Context, userID uint64, topic string) ([]dto.UserMemoryResult, error) {
	if userID == 0 || !userMemoryTopicPattern.MatchString(topic) {
		return nil, apperr.ErrInvalidParams
	}
	if err := s.repo.Delete(ctx, userID, topic); err != nil {
		return nil, err
	}
	return s.List(ctx, userID)
}

func validateUserMemory(in dto.SaveUserMemoryParams) error {
	if in.UserID == 0 || !userMemoryTopicPattern.MatchString(in.Topic) {
		return apperr.ErrInvalidParams
	}
	n := utf8.RuneCountInString(in.Content)
	if n < 1 || n > maxUserMemoryContentRunes {
		return apperr.ErrInvalidParams
	}
	return nil
}
