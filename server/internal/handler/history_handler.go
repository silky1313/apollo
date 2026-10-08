package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/history"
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
	Path string `json:"path" binding:"required,max=512" label:"路径"`
}

type progressRequest struct {
	Path        string  `json:"path" binding:"required,max=512" label:"路径"`
	PositionSec float64 `json:"positionSec" binding:"gte=0" label:"播放位置"`
	DurationSec float64 `json:"durationSec" binding:"gt=0" label:"总时长"`
	Ended       bool    `json:"ended"`
}

func (h *Handler) OpenVideo(c *gin.Context) {
	var req openRequest
	if !bindJSON(c, &req) {
		return
	}

	rec, err := h.history.Open(c.Request.Context(), auth.UserID(c), req.Path)
	if err != nil {
		h.writePlaybackErr(c, err, "failed to record open")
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
		h.writePlaybackErr(c, err, "failed to save progress")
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
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load history"})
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
	if errors.Is(err, history.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no playback record"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load history"})
		return
	}
	c.JSON(http.StatusOK, newPlaybackResponse(rec))
}

func (h *Handler) writePlaybackErr(c *gin.Context, err error, fallback string) {
	var input history.InputError
	if errors.As(err, &input) {
		c.JSON(http.StatusBadRequest, gin.H{"error": input.Error()})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
}
