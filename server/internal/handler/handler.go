package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/history"
	"github.com/silky/apollo/server/internal/user"
	"github.com/silky/apollo/server/internal/validate"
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
		c.JSON(http.StatusBadRequest, gin.H{"error": validate.Message(err)})
		return false
	}
	return true
}

func bindQuery(c *gin.Context, req any) bool {
	if err := c.ShouldBindQuery(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": validate.Message(err)})
		return false
	}
	return true
}
