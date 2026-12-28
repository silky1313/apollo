package server

import (
	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/handler"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
	"github.com/silky1313/apollo/video-server/internal/service"
	servicePlayback "github.com/silky1313/apollo/video-server/internal/service/playback"
	"github.com/silky1313/apollo/video-server/internal/store"
)

func newHandler(cfg *config.Config, metadataStore store.StorageBackend) (*handler.Handler, error) {
	videoCollectionRepo := dao.GetVideoCollectionRepository()
	videoViewHistoryRepo := dao.GetVideoViewHistoryRepository()
	videoCollections := service.NewVideoCollectionService(videoCollectionRepo, videoViewHistoryRepo)
	videos := service.NewVideoService(videoCollectionRepo)
	users := service.NewUserService(dao.GetUserRepository())
	videoViewHistory := service.NewVideoViewHistoryService(videoViewHistoryRepo, videoCollectionRepo, videos)
	userMemories := service.NewUserMemoryService(dao.GetUserMemoryRepository())
	playbackService, err := servicePlayback.NewPlaybackService(
		videoCollectionRepo,
		dao.GetMediaInfoRepository(),
		metadataStore,
		cfg.Playback.Storage.TranscodeDir,
		cfg.Playback.HwAccel,
	)
	if err != nil {
		return nil, err
	}
	return handler.New(cfg, users, videoViewHistory, videos, videoCollections, playbackService, userMemories), nil
}

func NewRouter(cfg *config.Config, h *handler.Handler) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(mid.Trace(), mid.AccessLog(), gin.Recovery(), mid.I18n(), mid.Errors(), mid.CORS(cfg.VideoServer.CORS.AllowedOrigins))
	registerProfile(r)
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
		protected.GET("/videos/search", h.SearchVideos)
		protected.GET("/videos/stream", h.StreamVideo)
		protected.GET("/videos/subtitle", h.GetSubtitle)

		// 流媒体协议
		protected.GET("/videos/playback/info", h.GetMediaInfo)
		protected.GET("/videos/playback/subtitle/:name", h.GetPlaybackSubtitle)
		protected.GET("/videos/playback/attachment/:name", h.GetPlaybackAttachment)
		protected.GET("/videos/playback/master.m3u8", h.GetMaster)
		protected.GET("/videos/playback/:video/:quality/index.m3u8", h.GetVideoIndex)
		protected.GET("/videos/playback/audio/:audio/:quality/index.m3u8", h.GetAudioIndex)
		protected.GET("/videos/playback/:video/:quality/:chunk", h.GetVideoSegment)
		protected.GET("/videos/playback/audio/:audio/:quality/:chunk", h.GetAudioSegment)

		// 历史记录
		protected.GET("/videos/view_history", h.GetUserVideoViewHistory)
		protected.PUT("/videos/view_history", h.UpdateVideoViewHistory)
		protected.GET("/settings/videos/collections", h.ListVideoCollectionDetails)
		protected.POST("/settings/videos/collections", h.CreateVideoCollection)
		protected.PUT("/settings/videos/collections/:id", h.UpdateVideoCollection)
		protected.DELETE("/settings/videos/collections/:id", h.DeleteVideoCollection)
		protected.GET("/settings/memories", h.GetSettingsMemories)
		protected.GET("/settings/streams", h.ListSettingsStreams)
	}

	// 内部接口，需要 agent token，供agent调用
	// TODO: 其实这个后续用rpc似乎是更合适的，后续再看看，当前先这样子
	internal := r.Group("/internal", mid.RequireAgentToken(cfg.Agent.Token))
	{
		internal.POST("/auth/verify", mid.RequireToken(cfg.Auth.JWTSecret), h.VerifyAuth)
		internal.GET("/agent/videos/search", h.SearchVideos)
		internal.GET("/agent/video_view_history", h.GetVideoViewHistory)
		internal.GET("/agent/memories", h.ListUserMemories)
		internal.POST("/agent/memories", h.SaveUserMemory)
		internal.DELETE("/agent/memories", h.DeleteUserMemory)
	}
}
