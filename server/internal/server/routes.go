package server

import (
	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/server/internal/config"
	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/handler"
	"github.com/silky1313/apollo/server/internal/http/mid"
	"github.com/silky1313/apollo/server/internal/service"
)

func newHandler(cfg *config.Config) *handler.Handler {
	videoCollectionRepo := dao.VideoCollectionRepository()
	videoViewHistoryRepo := dao.VideoViewHistoryRepository()
	transactions := dao.Transactor()
	videoCollections := service.NewVideoCollectionService(videoCollectionRepo, videoViewHistoryRepo, transactions)
	videos := service.NewVideoService(videoCollectionRepo)
	users := service.NewUserService(dao.UserRepository())
	videoViewHistory := service.NewVideoViewHistoryService(videoViewHistoryRepo, videoCollectionRepo, videos, transactions)
	return handler.New(cfg, users, videoViewHistory, videos, videoCollections)
}

func NewRouter(cfg *config.Config, h *handler.Handler) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(mid.AccessLog(), gin.Recovery(), mid.I18n(), mid.Errors(), mid.CORS(cfg.Server.CORS.AllowedOrigins))
	registerRoutes(r, cfg, h)
	return r
}

func registerRoutes(r *gin.Engine, cfg *config.Config, h *handler.Handler) {
	r.NoRoute(mid.NotFound)
	r.NoMethod(mid.MethodNotAllowed)

	api := r.Group("/api")
	{
		api.POST("/auth/register", h.Register)
		api.POST("/auth/login", h.Login)
		api.POST("/auth/logout", h.Logout)
	}

	protected := api.Group("", mid.RequireToken(cfg.Auth.JWTSecret))
	{
		protected.GET("/auth/me", h.Me)
		protected.GET("/videos/collections", h.ListVideoCollections)
		protected.GET("/videos", h.ListVideos)
		protected.GET("/videos/stream", h.StreamVideo)
		protected.GET("/videos/subtitle", h.GetSubtitle)
		protected.GET("/videos/view_history", h.GetUserVideoViewHistory)
		protected.PUT("/videos/view_history", h.UpdateVideoViewHistory)
		protected.GET("/settings/videos/collections", h.ListVideoCollectionDetails)
		protected.POST("/settings/videos/collections", h.CreateVideoCollection)
		protected.PUT("/settings/videos/collections/:id", h.UpdateVideoCollection)
		protected.DELETE("/settings/videos/collections/:id", h.DeleteVideoCollection)
	}

	// 内部接口，需要 agent token，供agent调用
	// TODO: 其实这个后续用rpc似乎是更合适的，后续再看看，当前先这样子
	internal := r.Group("/internal", mid.RequireAgentToken(cfg.Agent.Token))
	{
		internal.POST("/auth/verify", mid.RequireToken(cfg.Auth.JWTSecret), h.VerifyAuth)
		internal.GET("/agent/videos/search", h.SearchVideos)
		internal.GET("/agent/video_view_history", h.GetVideoViewHistory)
	}
}
