package handler

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

type UserService interface {
	Register(context.Context, string, string) (*dto.UserResult, error)
	Login(context.Context, string, string) (*dto.UserResult, error)
	Get(context.Context, uint64) (*dto.UserResult, error)
	ListUsernames(context.Context, []uint64) (map[uint64]string, error)
}

type VideoViewHistoryService interface {
	UpdateHistory(context.Context, dto.UpdateVideoViewHistoryParams) error
	Get(context.Context, uint64, string, string) (*dto.VideoViewProgressResult, error)
	List(context.Context, uint64) ([]dto.VideoViewProgressResult, error)
	GetVideoViewHistory(context.Context, uint64) (dto.VideoViewHistoryResult, error)
}

type UserMemoryService interface {
	List(context.Context, uint64) ([]dto.UserMemoryResult, error)
	Save(context.Context, dto.SaveUserMemoryParams) ([]dto.UserMemoryResult, error)
	Delete(context.Context, uint64, string) ([]dto.UserMemoryResult, error)
}

type VideoService interface {
	ListVideoCollections(context.Context) ([]dto.VideoCollectionNameResult, error)
	ListVideos(context.Context, string, string) ([]dto.VideoResult, error)
	OpenVideo(context.Context, string, string) (*dto.OpenedMediaResult, error)
	ReadSubtitle(context.Context, string, string) (*dto.SubtitleResult, error)
	SearchVideos(context.Context, string, int) ([]dto.VideoSearchResult, error)
}

type VideoCollectionService interface {
	List(context.Context) ([]dto.VideoCollectionResult, error)
	Create(context.Context, dto.CreateVideoCollectionParams) (*dto.VideoCollectionResult, error)
	Update(context.Context, uint64, dto.UpdateVideoCollectionParams) (*dto.VideoCollectionResult, error)
	Delete(context.Context, uint64) error
}

type PlaybackService interface {
	GetMediaInfo(context.Context, dto.GetMediaInfoParams) (*dto.MediaInfoResult, error)
	GetSubtitle(context.Context, dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error)
	GetAttachment(context.Context, dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error)
	GetMaster(context.Context, dto.GetMasterParams) (string, error)
	GetVideoIndex(context.Context, dto.GetVideoIndexParams) (string, error)
	GetAudioIndex(context.Context, dto.GetAudioIndexParams) (string, error)
	GetVideoSegment(context.Context, dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error)
	GetAudioSegment(context.Context, dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error)
	ListRunningStreams() []dto.PlaybackStreamStatusResult
}

type Handler struct {
	cfg              *config.Config
	users            UserService
	videoViewHistory VideoViewHistoryService
	videos           VideoService
	videoCollections VideoCollectionService
	playbackService  PlaybackService
	userMemories     UserMemoryService
}

func New(
	cfg *config.Config,
	users UserService,
	videoViewHistory VideoViewHistoryService,
	videos VideoService,
	videoCollections VideoCollectionService,
	playbackService PlaybackService,
	userMemories UserMemoryService,
) *Handler {
	return &Handler{
		cfg:              cfg,
		users:            users,
		videoViewHistory: videoViewHistory,
		videos:           videos,
		videoCollections: videoCollections,
		playbackService:  playbackService,
		userMemories:     userMemories,
	}
}

func bindJSON(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		mid.Fail(c, bindError(err, apperr.ErrInvalidBody))
		return false
	}
	return true
}

func bindQuery(c *gin.Context, req any) bool {
	if err := c.ShouldBindQuery(req); err != nil {
		mid.Fail(c, bindError(err, apperr.ErrInvalidParams))
		return false
	}
	return true
}

// bindError 校验错误原样返回以输出字段文案，解码失败（坏 JSON、类型不符）归为 fallback。
func bindError(err error, fallback *apperr.Error) error {
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		return err
	}
	return fallback.Wrap(err)
}
