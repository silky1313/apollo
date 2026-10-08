package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type FolderInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type ConfigResponse struct {
	VideoFolders []FolderInfo `json:"videoFolders"`
}

func (h *Handler) GetConfig(c *gin.Context) {
	var videoFolders []FolderInfo
	for _, f := range h.cfg.Video.Folders {
		videoFolders = append(videoFolders, FolderInfo{Name: f.Name, Path: f.Path})
	}

	c.JSON(http.StatusOK, ConfigResponse{VideoFolders: videoFolders})
}
