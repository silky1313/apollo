package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func (h *Handler) ListUserMemories(c *gin.Context) {
	var q dto.UserMemoryQuery
	if !bindQuery(c, &q) {
		return
	}
	out, err := h.userMemories.List(c.Request.Context(), q.UserID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) SaveUserMemory(c *gin.Context) {
	var req dto.SaveUserMemoryRequest
	if !bindJSON(c, &req) {
		return
	}
	out, err := h.userMemories.Save(c.Request.Context(), dto.SaveUserMemoryParams{
		UserID:  req.UserID,
		Topic:   req.Topic,
		Content: req.Content,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) DeleteUserMemory(c *gin.Context) {
	var q dto.DeleteUserMemoryQuery
	if !bindQuery(c, &q) {
		return
	}
	out, err := h.userMemories.Delete(c.Request.Context(), q.UserID, q.Topic)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) GetSettingsMemories(c *gin.Context) {
	out, err := h.userMemories.List(c.Request.Context(), mid.UserID(c))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
