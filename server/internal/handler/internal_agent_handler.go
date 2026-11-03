package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/server/internal/http/mid"
	"github.com/silky1313/apollo/server/internal/service"
)

type verifyAuthResponse struct {
	UserID uint64 `json:"userId"`
}

type searchQuery struct {
	Query string `form:"query" binding:"required,min=1"`
	Limit int    `form:"limit"`
}

type userIDQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
}

// agent服务调用，check token是否有效
func (h *Handler) VerifyAuth(c *gin.Context) {
	userID := mid.UserID(c)
	if _, err := h.users.Get(c.Request.Context(), userID); err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			mid.Fail(c, mid.ErrUnauthorized.Wrap(err))
			return
		}
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, verifyAuthResponse{UserID: userID})
}

// 提供给tool使用，通过query搜索视频
func (h *Handler) SearchVideos(c *gin.Context) {
	var q searchQuery
	if !bindQuery(c, &q) {
		return
	}
	hits, err := h.videos.SearchVideos(c.Request.Context(), q.Query, q.Limit)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, hits)
}

func (h *Handler) GetVideoViewHistory(c *gin.Context) {
	var q userIDQuery
	if !bindQuery(c, &q) {
		return
	}
	out, err := h.videoViewHistory.GetVideoViewHistory(c.Request.Context(), q.UserID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
