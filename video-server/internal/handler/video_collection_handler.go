package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func (h *Handler) ListVideoCollectionDetails(c *gin.Context) {
	items, err := h.videoCollections.List(c.Request.Context())
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) CreateVideoCollection(c *gin.Context) {
	var req dto.CreateVideoCollectionRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := h.videoCollections.Create(c.Request.Context(), dto.CreateVideoCollectionParams{
		Name: req.Name,
		Path: req.Path,
	})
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
	var req dto.UpdateVideoCollectionRequest
	if !bindJSON(c, &req) {
		return
	}
	item, err := h.videoCollections.Update(c.Request.Context(), id, dto.UpdateVideoCollectionParams{
		Name: req.Name,
		Path: req.Path,
	})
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
