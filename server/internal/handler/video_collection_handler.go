package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"github.com/silky1313/apollo/server/internal/http/mid"
)

type videoCollectionRequest struct {
	Name string `json:"name" binding:"required,max=128"`
	Path string `json:"path" binding:"required,max=1024"`
}

func (h *Handler) ListVideoCollectionDetails(c *gin.Context) {
	items, err := h.videoCollections.List(c.Request.Context())
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) CreateVideoCollection(c *gin.Context) {
	var req videoCollectionRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := h.videoCollections.Create(c.Request.Context(), dto.VideoCollectionInput{Name: req.Name, Path: req.Path})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func (h *Handler) UpdateVideoCollection(c *gin.Context) {
	id, ok := parseVideoCollectionID(c)
	if !ok {
		return
	}
	var req videoCollectionRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := h.videoCollections.Update(c.Request.Context(), id, dto.VideoCollectionInput{Name: req.Name, Path: req.Path})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *Handler) DeleteVideoCollection(c *gin.Context) {
	id, ok := parseVideoCollectionID(c)
	if !ok {
		return
	}
	if err := h.videoCollections.Delete(c.Request.Context(), id); err != nil {
		mid.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func parseVideoCollectionID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		mid.Fail(c, apperr.ErrInvalidParams)
		return 0, false
	}
	return id, true
}
