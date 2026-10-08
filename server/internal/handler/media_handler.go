package handler

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/scanner"
)

type pathQuery struct {
	Path string `form:"path" binding:"required" label:"路径"`
}

func (h *Handler) ListVideos(c *gin.Context) {
	h.listMedia(c, h.cfg.Video.Folders, scanner.FileTypeVideo)
}

func (h *Handler) listMedia(c *gin.Context, folders []config.FolderConfig, fileType scanner.FileType) {
	queryPath := c.Query("path")

	// No path => return folder list (collections)
	if queryPath == "" {
		var items []scanner.FileInfo
		for _, f := range folders {
			items = append(items, scanner.FileInfo{
				Name:         f.Name,
				Path:         f.Name,
				IsDir:        true,
				IsCollection: true,
			})
		}
		c.JSON(http.StatusOK, items)
		return
	}

	baseDir, subPath, err := scanner.Resolve(folders, queryPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if _, err := scanner.WithinDir(baseDir, subPath); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}

	files, err := scanner.ScanDir(baseDir, subPath, fileType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to scan directory"})
		return
	}

	// Prefix paths with folder name for the frontend
	folderName := strings.SplitN(queryPath, "/", 2)[0]
	for i := range files {
		files[i].Path = folderName + "/" + files[i].Path
	}

	c.JSON(http.StatusOK, files)
}

func (h *Handler) StreamVideo(c *gin.Context) {
	h.streamMedia(c, h.cfg.Video.Folders)
}

func (h *Handler) streamMedia(c *gin.Context, folders []config.FolderConfig) {
	var q pathQuery
	if !bindQuery(c, &q) {
		return
	}

	baseDir, subPath, err := scanner.Resolve(folders, q.Path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fullPath, err := scanner.WithinDir(baseDir, subPath)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}

	file, err := os.Open(fullPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to stat file"})
		return
	}

	fileSize := stat.Size()
	contentType := detectContentType(fullPath)

	rangeHeader := c.GetHeader("Range")
	if rangeHeader == "" {
		c.Header("Content-Type", contentType)
		c.Header("Content-Length", strconv.FormatInt(fileSize, 10))
		c.Header("Accept-Ranges", "bytes")
		c.Status(http.StatusOK)
		io.Copy(c.Writer, file)
		return
	}

	// Parse Range header: bytes=start-end
	rangeHeader = strings.TrimPrefix(rangeHeader, "bytes=")
	rangeParts := strings.SplitN(rangeHeader, "-", 2)

	var start, end int64
	if rangeParts[0] == "" {
		// suffix range: -500
		suffix, _ := strconv.ParseInt(rangeParts[1], 10, 64)
		start = fileSize - suffix
		end = fileSize - 1
	} else {
		start, _ = strconv.ParseInt(rangeParts[0], 10, 64)
		if rangeParts[1] == "" {
			// open-ended: start-
			end = fileSize - 1
		} else {
			end, _ = strconv.ParseInt(rangeParts[1], 10, 64)
		}
	}

	if start < 0 || start >= fileSize || end >= fileSize || start > end {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", fileSize))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		return
	}

	contentLength := end - start + 1

	file.Seek(start, io.SeekStart)

	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(contentLength, 10))
	c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileSize))
	c.Header("Accept-Ranges", "bytes")
	c.Status(http.StatusPartialContent)

	io.CopyN(c.Writer, file, contentLength)
}

func (h *Handler) GetSubtitle(c *gin.Context) {
	var q pathQuery
	if !bindQuery(c, &q) {
		return
	}

	baseDir, subPath, err := scanner.Resolve(h.cfg.Video.Folders, q.Path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fullPath, err := scanner.WithinDir(baseDir, subPath)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}

	if !scanner.IsSubtitleFile(fullPath) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "not a subtitle file"})
		return
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subtitle file not found"})
		return
	}

	ext := strings.ToLower(filepath.Ext(fullPath))
	switch ext {
	case ".vtt":
		c.Data(http.StatusOK, "text/vtt; charset=utf-8", data)
	case ".srt":
		c.Data(http.StatusOK, "application/x-subrip; charset=utf-8", data)
	case ".ass":
		c.Data(http.StatusOK, "text/x-ssa; charset=utf-8", data)
	default:
		c.Data(http.StatusOK, "text/plain; charset=utf-8", data)
	}
}

func detectContentType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp4":
		return "video/mp4"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	case ".webm":
		return "video/webm"
	case ".flv":
		return "video/x-flv"
	case ".mov":
		return "video/quicktime"
	default:
		return "application/octet-stream"
	}
}
