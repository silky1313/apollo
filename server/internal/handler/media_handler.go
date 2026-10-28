package handler

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/http/mid"
)

type pathQuery struct {
	Path string `form:"path" binding:"required"`
}

func (h *Handler) ListVideos(c *gin.Context) {
	files, err := h.media.ListVideos(c.Query("path"))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, files)
}

func (h *Handler) StreamVideo(c *gin.Context) {
	var q pathQuery
	if !bindQuery(c, &q) {
		return
	}

	media, err := h.media.OpenVideo(q.Path)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	defer media.Reader.Close()

	fileSize := media.Size
	contentType := detectContentType(media.Path)

	rangeHeader := c.GetHeader("Range")
	if rangeHeader == "" {
		c.Header("Content-Type", contentType)
		c.Header("Content-Length", strconv.FormatInt(fileSize, 10))
		c.Header("Accept-Ranges", "bytes")
		c.Status(http.StatusOK)
		_, _ = io.Copy(c.Writer, media.Reader)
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

	if _, err := media.Reader.Seek(start, io.SeekStart); err != nil {
		mid.Fail(c, err)
		return
	}

	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(contentLength, 10))
	c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, fileSize))
	c.Header("Accept-Ranges", "bytes")
	c.Status(http.StatusPartialContent)

	_, _ = io.CopyN(c.Writer, media.Reader, contentLength)
}

func (h *Handler) GetSubtitle(c *gin.Context) {
	var q pathQuery
	if !bindQuery(c, &q) {
		return
	}

	subtitle, err := h.media.ReadSubtitle(q.Path)
	if err != nil {
		mid.Fail(c, err)
		return
	}

	ext := strings.ToLower(filepath.Ext(subtitle.Path))
	switch ext {
	case ".vtt":
		c.Data(http.StatusOK, "text/vtt; charset=utf-8", subtitle.Data)
	case ".srt":
		c.Data(http.StatusOK, "application/x-subrip; charset=utf-8", subtitle.Data)
	case ".ass":
		c.Data(http.StatusOK, "text/x-ssa; charset=utf-8", subtitle.Data)
	default:
		c.Data(http.StatusOK, "text/plain; charset=utf-8", subtitle.Data)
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
