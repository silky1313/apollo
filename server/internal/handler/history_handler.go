package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/history"
	"github.com/silky/apollo/server/internal/http/respond"
)

type playbackResponse struct {
	history.Record
	ResumeSec float64 `json:"resumeSec"`
}

func newPlaybackResponse(rec *history.Record) playbackResponse {
	return playbackResponse{Record: *rec, ResumeSec: rec.ResumeSec()}
}

// path 上限对应 playback.path 的 VARCHAR(512)。
type openRequest struct {
	Path string `json:"path" binding:"required,max=512"`
}

type progressRequest struct {
	Path        string  `json:"path" binding:"required,max=512"`
	PositionSec float64 `json:"positionSec" binding:"gte=0"`
	DurationSec float64 `json:"durationSec" binding:"gt=0"`
	Ended       bool    `json:"ended"`
}

func (h *Handler) OpenVideo(c *gin.Context) {
	var req openRequest
	if !bindJSON(c, &req) {
		return
	}

	rec, err := h.history.Open(c.Request.Context(), auth.UserID(c), req.Path)
	if err != nil {
		respond.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, newPlaybackResponse(rec))
}

func (h *Handler) SaveProgress(c *gin.Context) {
	var req progressRequest
	if !bindJSON(c, &req) {
		return
	}

	err := h.history.SaveProgress(c.Request.Context(), auth.UserID(c), req.Path, req.PositionSec, req.DurationSec, req.Ended)
	if err != nil {
		respond.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) GetHistory(c *gin.Context) {
	userID := auth.UserID(c)

	path := c.Query("path")
	if path == "" {
		recs, err := h.history.List(c.Request.Context(), userID)
		if err != nil {
			respond.Fail(c, err)
			return
		}
		out := make([]playbackResponse, 0, len(recs))
		for i := range recs {
			out = append(out, newPlaybackResponse(&recs[i]))
		}
		c.JSON(http.StatusOK, out)
		return
	}

	rec, err := h.history.Get(c.Request.Context(), userID, path)
	if err != nil {
		respond.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, newPlaybackResponse(rec))
}
