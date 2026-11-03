package handler

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky1313/apollo/server/internal/config"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"github.com/silky1313/apollo/server/internal/http/mid"
	"github.com/silky1313/apollo/server/internal/service"
)

type UserService interface {
	Register(context.Context, string, string) (*dto.User, error)
	Login(context.Context, string, string) (*dto.User, error)
	Get(context.Context, uint64) (*dto.User, error)
}

type VideoViewHistoryService interface {
	UpdateHistory(context.Context, dto.UpdateHistory) error
	Get(context.Context, uint64, string, string) (*dto.Record, error)
	List(context.Context, uint64) ([]dto.Record, error)
	GetVideoViewHistory(context.Context, uint64) (dto.VideoViewHistory, error)
}

type VideoService interface {
	ListVideoCollections(context.Context) ([]dto.VideoCollection, error)
	ListVideos(context.Context, string, string) ([]dto.FileInfo, error)
	OpenVideo(context.Context, string, string) (*service.OpenedMedia, error)
	ReadSubtitle(context.Context, string, string) (*dto.Subtitle, error)
	SearchVideos(context.Context, string, int) ([]dto.VideoHit, error)
}

type VideoCollectionService interface {
	List(context.Context) ([]dto.VideoCollectionDetails, error)
	Create(context.Context, dto.VideoCollectionInput) (*dto.VideoCollectionDetails, error)
	Update(context.Context, uint64, dto.VideoCollectionInput) (*dto.VideoCollectionDetails, error)
	Delete(context.Context, uint64) error
}

type Handler struct {
	cfg              *config.Config
	users            UserService
	videoViewHistory VideoViewHistoryService
	videos           VideoService
	videoCollections VideoCollectionService
}

func New(
	cfg *config.Config,
	users UserService,
	videoViewHistory VideoViewHistoryService,
	videos VideoService,
	videoCollections VideoCollectionService,
) *Handler {
	return &Handler{
		cfg:              cfg,
		users:            users,
		videoViewHistory: videoViewHistory,
		videos:           videos,
		videoCollections: videoCollections,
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
