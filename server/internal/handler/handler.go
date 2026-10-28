package handler

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/silky/apollo/server/internal/service"
)

type UserService interface {
	Register(context.Context, string, string) (*service.User, error)
	Login(context.Context, string, string) (*service.User, error)
	Get(context.Context, uint64) (*service.User, error)
}

type HistoryService interface {
	Open(context.Context, uint64, string) (*service.Record, error)
	SaveProgress(context.Context, uint64, string, float64, float64, bool) error
	Get(context.Context, uint64, string) (*service.Record, error)
	List(context.Context, uint64) ([]service.Record, error)
	AgentHistory(context.Context, uint64) (service.AgentHistory, error)
}

type MediaService interface {
	ListVideos(string) ([]service.FileInfo, error)
	OpenVideo(string) (*service.OpenedMedia, error)
	ReadSubtitle(string) (*service.Subtitle, error)
	SearchVideos(string, int) ([]service.VideoHit, error)
}

type Handler struct {
	cfg     *config.Config
	users   UserService
	history HistoryService
	media   MediaService
}

func New(cfg *config.Config, users UserService, history HistoryService, media MediaService) *Handler {
	return &Handler{cfg: cfg, users: users, history: history, media: media}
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
