package handler

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/history"
	"github.com/silky/apollo/server/internal/http/respond"
	"github.com/silky/apollo/server/internal/user"
)

type Handler struct {
	cfg     *config.Config
	agent   *agent.Client
	users   *user.Service
	history *history.Service
}

func New(cfg *config.Config, agentClient *agent.Client, users *user.Service, hist *history.Service) *Handler {
	return &Handler{cfg: cfg, agent: agentClient, users: users, history: hist}
}

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.NoRoute(respond.NotFound)
	r.NoMethod(respond.MethodNotAllowed)

	api := r.Group("/api")

	api.POST("/auth/register", h.Register)
	api.POST("/auth/login", h.Login)
	api.POST("/auth/logout", h.Logout)

	protected := api.Group("", auth.Require(h.cfg.Auth.JWTSecret))
	{
		protected.GET("/auth/me", h.Me)

		protected.GET("/config", h.GetConfig)

		protected.GET("/videos", h.ListVideos)
		protected.GET("/videos/stream", h.StreamVideo)
		protected.GET("/videos/subtitle", h.GetSubtitle)

		protected.GET("/videos/history", h.GetHistory)
		protected.POST("/videos/history/open", h.OpenVideo)
		protected.POST("/videos/history/progress", h.SaveProgress)

		protected.POST("/agent/movie/chat", h.MovieChat)
	}
}

func bindJSON(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		respond.Fail(c, bindError(err, apperr.ErrInvalidBody))
		return false
	}
	return true
}

func bindQuery(c *gin.Context, req any) bool {
	if err := c.ShouldBindQuery(req); err != nil {
		respond.Fail(c, bindError(err, apperr.ErrInvalidParams))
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
