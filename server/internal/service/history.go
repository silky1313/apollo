package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"unicode/utf8"

	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

const (
	maxPositionOverrun   = 1.05
	historyListLimit     = 500
	maxCollectionNameLen = 128
	maxHistoryPathLen    = 512
)

var (
	ErrHistoryNotFound    = apperr.New(http.StatusNotFound, "history.not_found")
	ErrPositionOutOfRange = apperr.New(http.StatusBadRequest, "history.position_out_of_range")
)

type historyRepository interface {
	UpdateHistory(context.Context, dao.VideoViewHistory) error
	Get(context.Context, uint64, string, string) (*dao.VideoViewHistory, error)
	List(context.Context, uint64, int) ([]dao.VideoViewHistory, error)
}

type videoValidator interface {
	ValidateVideo(string, string) error
}

type HistoryService struct {
	repo   historyRepository
	videos videoValidator
}

func NewHistoryService(repo historyRepository, videos videoValidator) *HistoryService {
	return &HistoryService{repo: repo, videos: videos}
}

func (s *HistoryService) UpdateHistory(ctx context.Context, in dto.UpdateHistory) error {
	if err := validateHistoryRef(in.Collection, in.Path); err != nil {
		return err
	}
	if err := s.videos.ValidateVideo(in.Collection, in.Path); err != nil {
		return err
	}
	position, err := normalizeProgress(in.PositionSec, in.DurationSec, in.Ended)
	if err != nil {
		return err
	}
	return s.repo.UpdateHistory(ctx, dao.VideoViewHistory{
		UserID:         in.UserID,
		CollectionName: in.Collection,
		Path:           in.Path,
		PositionSec:    position,
		DurationSec:    in.DurationSec,
	})
}

func (s *HistoryService) Get(ctx context.Context, userID uint64, collection, relPath string) (*dto.Record, error) {
	if err := validateHistoryRef(collection, relPath); err != nil {
		return nil, err
	}
	rec, err := s.repo.Get(ctx, userID, collection, relPath)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrHistoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return recordFromDAO(rec), nil
}

func (s *HistoryService) List(ctx context.Context, userID uint64) ([]dto.Record, error) {
	recs, err := s.repo.List(ctx, userID, historyListLimit)
	if err != nil {
		return nil, err
	}
	out := make([]dto.Record, 0, len(recs))
	for i := range recs {
		out = append(out, *recordFromDAO(&recs[i]))
	}
	return out, nil
}

func normalizeProgress(positionSec, durationSec float64, ended bool) (float64, error) {
	if positionSec > durationSec*maxPositionOverrun {
		return 0, ErrPositionOutOfRange
	}
	position := math.Min(positionSec, durationSec)
	if ended {
		position = durationSec
	}
	return position, nil
}

func recordFromDAO(rec *dao.VideoViewHistory) *dto.Record {
	return &dto.Record{
		UserID:      rec.UserID,
		Collection:  rec.CollectionName,
		Path:        rec.Path,
		PositionSec: rec.PositionSec,
		DurationSec: rec.DurationSec,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
	}
}

const (
	maxWatchingInPrompt = 30
	maxFinishedInPrompt = 50
	maxBarelyInPrompt   = 20
)

func (s *HistoryService) GetVideoViewHistory(ctx context.Context, userID uint64) (dto.VideoViewHistory, error) {
	recs, err := s.List(ctx, userID)
	if err != nil {
		return dto.VideoViewHistory{}, err
	}
	return s.groupHistory(recs), nil
}

func (s *HistoryService) groupHistory(recs []dto.Record) dto.VideoViewHistory {
	return classifyRecords(recs, func(collection, relPath string) bool {
		return s.videos.ValidateVideo(collection, relPath) == nil
	})
}

func classifyRecords(recs []dto.Record, keep func(string, string) bool) dto.VideoViewHistory {
	out := dto.VideoViewHistory{
		Watching:      make([]dto.WatchingItem, 0),
		Finished:      make([]dto.FinishedItem, 0),
		BarelyWatched: make([]dto.BarelyItem, 0),
	}
	for i := range recs {
		rec := &recs[i]
		if !keep(rec.Collection, rec.Path) {
			continue
		}
		day := rec.CreatedAt.Local().Format("2006-01-02")
		switch {
		case rec.Finished():
			if len(out.Finished) < maxFinishedInPrompt {
				out.Finished = append(out.Finished, dto.FinishedItem{Collection: rec.Collection, Path: rec.Path, CreatedAt: day})
			}
		case rec.BarelyWatched():
			if len(out.BarelyWatched) < maxBarelyInPrompt {
				out.BarelyWatched = append(out.BarelyWatched, dto.BarelyItem{Collection: rec.Collection, Path: rec.Path, CreatedAt: day})
			}
		default:
			if len(out.Watching) < maxWatchingInPrompt {
				out.Watching = append(out.Watching, dto.WatchingItem{
					Collection: rec.Collection,
					Path:       rec.Path,
					Position:   formatSeconds(rec.PositionSec),
					Duration:   formatSeconds(rec.DurationSec),
					CreatedAt:  day,
				})
			}
		}
	}
	return out
}

func validateHistoryRef(collection, relPath string) error {
	if collection == "" || relPath == "" ||
		utf8.RuneCountInString(collection) > maxCollectionNameLen ||
		utf8.RuneCountInString(relPath) > maxHistoryPathLen {
		return apperr.ErrInvalidParams
	}
	return nil
}

func formatSeconds(sec float64) string {
	total := int(sec)
	h, m, s := total/3600, total%3600/60, total%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d小时%d分%d秒", h, m, s)
	case m > 0:
		return fmt.Sprintf("%d分%d秒", m, s)
	default:
		return fmt.Sprintf("%d秒", s)
	}
}
