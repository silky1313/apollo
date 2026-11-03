package handler

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"github.com/silky1313/apollo/server/internal/http/mid"
)

type videoQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path"`
}

type videoViewHistoryResponse struct {
	dto.Record
	ResumeSec float64 `json:"resumeSec"`
}

type progressRequest struct {
	VideoCollection string  `json:"collection" binding:"required"`
	Path            string  `json:"path" binding:"required"`
	PositionSec     float64 `json:"positionSec" binding:"gte=0"`
	DurationSec     float64 `json:"durationSec" binding:"gt=0"`
	Ended           bool    `json:"ended"`
}

func (h *Handler) ListVideoCollections(c *gin.Context) {
	items, err := h.videos.ListVideoCollections(c.Request.Context())
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *Handler) ListVideos(c *gin.Context) {
	var q videoQuery
	if !bindQuery(c, &q) {
		return
	}
	files, err := h.videos.ListVideos(c.Request.Context(), q.VideoCollection, q.Path)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, files)
}

func (h *Handler) StreamVideo(c *gin.Context) {
	var q videoQuery
	if !bindQuery(c, &q) {
		return
	}
	if q.Path == "" {
		mid.Fail(c, apperr.ErrInvalidParams)
		return
	}

	media, err := h.videos.OpenVideo(c.Request.Context(), q.VideoCollection, q.Path)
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
		// 如果 start 为空，则表示从文件末尾开始
		// suffix range: -500
		suffix, _ := strconv.ParseInt(rangeParts[1], 10, 64)
		start = fileSize - suffix
		end = fileSize - 1
	} else {
		// 如果 start 不为空，则表示从文件开始处开始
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
	var q videoQuery
	if !bindQuery(c, &q) {
		return
	}
	if q.Path == "" {
		mid.Fail(c, apperr.ErrInvalidParams)
		return
	}

	subtitle, err := h.videos.ReadSubtitle(c.Request.Context(), q.VideoCollection, q.Path)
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

func (h *Handler) GetUserVideoViewHistory(c *gin.Context) {
	userID := mid.UserID(c)

	videoCollection := c.Query("collection")
	path := c.Query("path")
	if videoCollection == "" && path == "" {
		recs, err := h.videoViewHistory.List(c.Request.Context(), userID)
		if err != nil {
			mid.Fail(c, err)
			return
		}
		out := make([]videoViewHistoryResponse, 0, len(recs))
		for i := range recs {
			out = append(out, newVideoViewHistoryResponse(&recs[i]))
		}
		c.JSON(http.StatusOK, out)
		return
	}
	if videoCollection == "" || path == "" {
		mid.Fail(c, apperr.ErrInvalidParams)
		return
	}

	rec, err := h.videoViewHistory.Get(c.Request.Context(), userID, videoCollection, path)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, newVideoViewHistoryResponse(rec))
}

func (h *Handler) UpdateVideoViewHistory(c *gin.Context) {
	var req progressRequest
	if !bindJSON(c, &req) {
		return
	}

	err := h.videoViewHistory.UpdateHistory(c.Request.Context(), dto.UpdateHistory{
		UserID:          mid.UserID(c),
		VideoCollection: req.VideoCollection,
		Path:            req.Path,
		PositionSec:     req.PositionSec,
		DurationSec:     req.DurationSec,
		Ended:           req.Ended,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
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

func newVideoViewHistoryResponse(rec *dto.Record) videoViewHistoryResponse {
	return videoViewHistoryResponse{Record: *rec, ResumeSec: rec.ResumeSec()}
}
