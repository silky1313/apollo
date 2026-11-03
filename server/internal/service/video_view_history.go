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
	maxPositionOverrun         = 1.05
	videoViewHistoryListLimit  = 500
	maxVideoViewHistoryPathLen = 512
	finishedRemainSec          = 30
	finishedRatio              = 0.99
	minResumeSec               = 5
	barelyWatchedSec           = 30
)

var (
	ErrHistoryNotFound    = apperr.New(http.StatusNotFound, "history.not_found")
	ErrPositionOutOfRange = apperr.New(http.StatusBadRequest, "history.position_out_of_range")
)

type videoViewHistoryRepository interface {
	UpdateHistory(context.Context, dao.VideoViewHistory) error
	Get(context.Context, uint64, uint64, string) (*dao.VideoViewHistory, error)
	List(context.Context, uint64, int) ([]dao.VideoViewHistory, error)
}

type videoCollectionResolver interface {
	List(context.Context) ([]dao.VideoCollection, error)
	GetByName(context.Context, string) (*dao.VideoCollection, error)
	GetByIDForUpdate(context.Context, uint64) (*dao.VideoCollection, error)
}

type videoValidator interface {
	ValidateVideo(context.Context, string, string) error
}

type VideoViewHistoryService struct {
	repo             videoViewHistoryRepository
	videoCollections videoCollectionResolver
	videos           videoValidator
	transactions     transactor
}

func NewVideoViewHistoryService(
	repo videoViewHistoryRepository,
	videoCollections videoCollectionResolver,
	videos videoValidator,
	transactions transactor,
) *VideoViewHistoryService {
	return &VideoViewHistoryService{
		repo:             repo,
		videoCollections: videoCollections,
		videos:           videos,
		transactions:     transactions,
	}
}

func (s *VideoViewHistoryService) UpdateHistory(ctx context.Context, in dto.UpdateVideoViewHistoryParams) error {
	if err := validateVideoViewHistoryRef(in.VideoCollection, in.Path); err != nil {
		return err
	}
	position, err := normalizeProgress(in.PositionSec, in.DurationSec, in.Ended)
	if err != nil {
		return err
	}
	err = s.transactions.WithinTransaction(ctx, func(txCtx context.Context) error {
		videoCollection, err := s.videoCollections.GetByName(txCtx, in.VideoCollection)
		if err != nil {
			return err
		}
		videoCollection, err = s.videoCollections.GetByIDForUpdate(txCtx, videoCollection.ID)
		if err != nil {
			return err
		}
		if videoCollection.Name != in.VideoCollection {
			return gorm.ErrRecordNotFound
		}
		if err := s.videos.ValidateVideo(txCtx, in.VideoCollection, in.Path); err != nil {
			return err
		}
		return s.repo.UpdateHistory(txCtx, dao.VideoViewHistory{
			UserID:            in.UserID,
			VideoCollectionID: videoCollection.ID,
			Path:              in.Path,
			PositionSec:       position,
			DurationSec:       in.DurationSec,
		})
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrFolderNotFound.With("Folder", in.VideoCollection)
	}
	return err
}

func (s *VideoViewHistoryService) Get(
	ctx context.Context,
	userID uint64,
	videoCollectionName,
	relPath string,
) (*dto.VideoViewProgressResult, error) {
	if err := validateVideoViewHistoryRef(videoCollectionName, relPath); err != nil {
		return nil, err
	}
	videoCollection, err := s.videoCollections.GetByName(ctx, videoCollectionName)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrHistoryNotFound
	}
	if err != nil {
		return nil, err
	}
	rec, err := s.repo.Get(ctx, userID, videoCollection.ID, relPath)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrHistoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return videoViewProgressFromDAO(rec, videoCollection.Name), nil
}

func (s *VideoViewHistoryService) List(ctx context.Context, userID uint64) ([]dto.VideoViewProgressResult, error) {
	recs, err := s.repo.List(ctx, userID, videoViewHistoryListLimit)
	if err != nil {
		return nil, err
	}
	videoCollections, err := s.videoCollections.List(ctx)
	if err != nil {
		return nil, err
	}
	videoCollectionNames := make(map[uint64]string, len(videoCollections))
	for i := range videoCollections {
		videoCollectionNames[videoCollections[i].ID] = videoCollections[i].Name
	}
	out := make([]dto.VideoViewProgressResult, 0, len(recs))
	for i := range recs {
		name, ok := videoCollectionNames[recs[i].VideoCollectionID]
		if ok {
			out = append(out, *videoViewProgressFromDAO(&recs[i], name))
		}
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

func videoViewProgressFromDAO(
	rec *dao.VideoViewHistory,
	videoCollection string,
) *dto.VideoViewProgressResult {
	out := &dto.VideoViewProgressResult{
		UserID:          rec.UserID,
		VideoCollection: videoCollection,
		Path:            rec.Path,
		PositionSec:     rec.PositionSec,
		DurationSec:     rec.DurationSec,
		CreatedAt:       rec.CreatedAt,
		UpdatedAt:       rec.UpdatedAt,
	}
	out.ResumeSec = resumeSec(out)
	return out
}

func isFinished(progress *dto.VideoViewProgressResult) bool {
	if progress.DurationSec <= 0 {
		return false
	}
	return progress.DurationSec-progress.PositionSec < finishedRemainSec ||
		progress.PositionSec/progress.DurationSec >= finishedRatio
}

func isBarelyWatched(progress *dto.VideoViewProgressResult) bool {
	return !isFinished(progress) && progress.PositionSec < barelyWatchedSec
}

func resumeSec(progress *dto.VideoViewProgressResult) float64 {
	if isFinished(progress) || progress.PositionSec < minResumeSec {
		return 0
	}
	return progress.PositionSec
}

const (
	maxWatchingInPrompt = 30
	maxFinishedInPrompt = 50
	maxBarelyInPrompt   = 20
)

func (s *VideoViewHistoryService) GetVideoViewHistory(
	ctx context.Context,
	userID uint64,
) (dto.VideoViewHistoryResult, error) {
	recs, err := s.List(ctx, userID)
	if err != nil {
		return dto.VideoViewHistoryResult{}, err
	}
	return s.groupHistory(ctx, recs), nil
}

func (s *VideoViewHistoryService) groupHistory(
	ctx context.Context,
	recs []dto.VideoViewProgressResult,
) dto.VideoViewHistoryResult {
	return classifyRecords(recs, func(videoCollection, relPath string) bool {
		return s.videos.ValidateVideo(ctx, videoCollection, relPath) == nil
	})
}

func classifyRecords(
	recs []dto.VideoViewProgressResult,
	keep func(string, string) bool,
) dto.VideoViewHistoryResult {
	out := dto.VideoViewHistoryResult{
		Watching:      make([]dto.WatchingVideoResult, 0),
		Finished:      make([]dto.FinishedVideoResult, 0),
		BarelyWatched: make([]dto.BarelyWatchedVideoResult, 0),
	}
	for i := range recs {
		rec := &recs[i]
		if !keep(rec.VideoCollection, rec.Path) {
			continue
		}
		day := rec.CreatedAt.Local().Format("2006-01-02")
		switch {
		case isFinished(rec):
			if len(out.Finished) < maxFinishedInPrompt {
				out.Finished = append(out.Finished, dto.FinishedVideoResult{
					VideoCollection: rec.VideoCollection,
					Path:            rec.Path,
					CreatedAt:       day,
				})
			}
		case isBarelyWatched(rec):
			if len(out.BarelyWatched) < maxBarelyInPrompt {
				out.BarelyWatched = append(out.BarelyWatched, dto.BarelyWatchedVideoResult{
					VideoCollection: rec.VideoCollection,
					Path:            rec.Path,
					CreatedAt:       day,
				})
			}
		default:
			if len(out.Watching) < maxWatchingInPrompt {
				out.Watching = append(out.Watching, dto.WatchingVideoResult{
					VideoCollection: rec.VideoCollection,
					Path:            rec.Path,
					Position:        formatSeconds(rec.PositionSec),
					Duration:        formatSeconds(rec.DurationSec),
					CreatedAt:       day,
				})
			}
		}
	}
	return out
}

func validateVideoViewHistoryRef(videoCollection, relPath string) error {
	if videoCollection == "" || relPath == "" ||
		utf8.RuneCountInString(videoCollection) > maxVideoCollectionNameLen ||
		utf8.RuneCountInString(relPath) > maxVideoViewHistoryPathLen {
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
