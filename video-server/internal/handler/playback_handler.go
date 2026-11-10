package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func (h *Handler) GetMediaInfo(c *gin.Context) {
	var query dto.GetMediaInfoQuery
	if !bindQuery(c, &query) {
		return
	}
	result, err := h.playbackService.GetMediaInfo(c.Request.Context(), dto.GetMediaInfoParams{
		VideoCollection: query.VideoCollection,
		Path:            query.Path,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) GetPlaybackSubtitle(c *gin.Context) {
	c.Status(http.StatusNotImplemented)
}
