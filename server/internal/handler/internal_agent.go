package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/http/mid"
)

type searchQuery struct {
	Query string `form:"query" binding:"required,min=1"`
	Limit int    `form:"limit"`
}

type userIDQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
}

func (h *Handler) SearchAgentVideos(c *gin.Context) {
	var q searchQuery
	if !bindQuery(c, &q) {
		return
	}
	hits, err := h.media.SearchVideos(q.Query, q.Limit)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, hits)
}

func (h *Handler) AgentHistory(c *gin.Context) {
	var q userIDQuery
	if !bindQuery(c, &q) {
		return
	}
	out, err := h.history.AgentHistory(c.Request.Context(), q.UserID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
