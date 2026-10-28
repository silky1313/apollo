package server

import (
	"crypto/subtle"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/handler"
	"github.com/silky/apollo/server/internal/http/mid"
)

func NewRouter(cfg *config.Config, h *handler.Handler) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(mid.AccessLog(), gin.Recovery(), mid.I18n(), mid.Errors(), corsMiddleware(cfg.Server.CORS))
	registerRoutes(r, cfg, h)
	return r
}

func registerRoutes(r *gin.Engine, cfg *config.Config, h *handler.Handler) {
	r.NoRoute(mid.NotFound)
	r.NoMethod(mid.MethodNotAllowed)

	api := r.Group("/api")
	api.POST("/auth/register", h.Register)
	api.POST("/auth/login", h.Login)
	api.POST("/auth/logout", h.Logout)

	protected := api.Group("", auth.Require(cfg.Auth.JWTSecret))
	protected.GET("/auth/me", h.Me)
	protected.GET("/config", h.GetConfig)
	protected.GET("/videos", h.ListVideos)
	protected.GET("/videos/stream", h.StreamVideo)
	protected.GET("/videos/subtitle", h.GetSubtitle)
	protected.GET("/videos/history", h.GetHistory)
	protected.POST("/videos/history/open", h.OpenVideo)
	protected.POST("/videos/history/progress", h.SaveProgress)

	internal := r.Group("/internal", requireAgentToken(cfg.Agent.Token))
	internal.POST("/auth/verify", auth.Require(cfg.Auth.JWTSecret), h.VerifyAuth)
	internal.GET("/agent/videos/search", h.SearchAgentVideos)
	internal.GET("/agent/history", h.AgentHistory)
}

func corsMiddleware(cfg config.CORSConfig) gin.HandlerFunc {
	allowedOrigins := cfg.AllowedOrigins
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{"http://localhost:5173"}
	}
	return cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "Accept-Language"},
		ExposeHeaders:    []string{"Content-Length", "Content-Range", "Accept-Ranges"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})
}

// 空口令一律拒绝，避免未配置时 Bearer 空串对上空串。
func requireAgentToken(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || !agentTokenOK(token, got) {
			mid.Fail(c, auth.ErrAgentUnauthorized)
			return
		}
		c.Next()
	}
}

func agentTokenOK(want, got string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
