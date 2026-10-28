package service

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"github.com/silky/apollo/server/internal/dao"
	"github.com/silky/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

const (
	finishedRemainSec  = 30
	finishedRatio      = 0.9
	minResumeSec       = 5
	barelyWatchedSec   = 30
	maxPositionOverrun = 1.05
	historyListLimit   = 500
)

var (
	ErrHistoryNotFound    = apperr.New(http.StatusNotFound, "history.not_found")
	ErrPositionOutOfRange = apperr.New(http.StatusBadRequest, "history.position_out_of_range")
)

type Record struct {
	UserID        uint64    `json:"-"`
	Path          string    `json:"path"`
	PositionSec   float64   `json:"positionSec"`
	DurationSec   float64   `json:"durationSec"`
	OpenCount     uint32    `json:"openCount"`
	FirstOpenedAt time.Time `json:"firstOpenedAt"`
	LastOpenedAt  time.Time `json:"lastOpenedAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

func (r *Record) Finished() bool {
	if r.DurationSec <= 0 {
		return false
	}
	return r.DurationSec-r.PositionSec < finishedRemainSec || r.PositionSec/r.DurationSec >= finishedRatio
}

func (r *Record) BarelyWatched() bool {
	return !r.Finished() && r.PositionSec < barelyWatchedSec
}

func (r *Record) ResumeSec() float64 {
	if r.Finished() || r.PositionSec < minResumeSec {
		return 0
	}
	return r.PositionSec
}

type playbackRepository interface {
	Open(context.Context, uint64, string) (*dao.Playback, error)
	SaveProgress(context.Context, uint64, string, float64, float64) error
	Get(context.Context, uint64, string) (*dao.Playback, error)
	List(context.Context, uint64, int) ([]dao.Playback, error)
}

type videoValidator interface {
	ValidateVideo(string) error
}

type HistoryService struct {
	repo  playbackRepository
	media videoValidator
}

func NewHistoryService(repo playbackRepository, media videoValidator) *HistoryService {
	return &HistoryService{repo: repo, media: media}
}

func (s *HistoryService) Open(ctx context.Context, userID uint64, path string) (*Record, error) {
	if err := s.media.ValidateVideo(path); err != nil {
		return nil, err
	}
	rec, err := s.repo.Open(ctx, userID, path)
	if err != nil {
		return nil, err
	}
	return recordFromDAO(rec), nil
}

func (s *HistoryService) SaveProgress(ctx context.Context, userID uint64, path string, positionSec, durationSec float64, ended bool) error {
	if err := s.media.ValidateVideo(path); err != nil {
		return err
	}
	position, err := normalizeProgress(positionSec, durationSec, ended)
	if err != nil {
		return err
	}
	return s.repo.SaveProgress(ctx, userID, path, position, durationSec)
}

func (s *HistoryService) Get(ctx context.Context, userID uint64, path string) (*Record, error) {
	rec, err := s.repo.Get(ctx, userID, path)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrHistoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return recordFromDAO(rec), nil
}

func (s *HistoryService) List(ctx context.Context, userID uint64) ([]Record, error) {
	recs, err := s.repo.List(ctx, userID, historyListLimit)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(recs))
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

func recordFromDAO(rec *dao.Playback) *Record {
	return &Record{
		UserID:        rec.UserID,
		Path:          rec.Path,
		PositionSec:   rec.PositionSec,
		DurationSec:   rec.DurationSec,
		OpenCount:     rec.OpenCount,
		FirstOpenedAt: rec.FirstOpenedAt,
		LastOpenedAt:  rec.LastOpenedAt,
		UpdatedAt:     rec.UpdatedAt,
	}
}
