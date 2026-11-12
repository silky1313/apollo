package handler

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/asticode/go-astisub"
	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
	"github.com/silky1313/apollo/video-server/internal/service/playback"
)

func (h *Handler) GetMediaInfo(c *gin.Context) {
	var query dto.GetMediaInfoQuery
	if !bindQuery(c, &query) {
		return
	}
	result, err := h.playbackService.GetMediaInfo(c.Request.Context(), dto.GetMediaInfoParams{
		VideoCollection: query.VideoCollection,
		Path:            query.Path,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, result)
}

func (h *Handler) GetPlaybackSubtitle(c *gin.Context) {
	var query dto.GetPlaybackSubtitleQuery
	if !bindQuery(c, &query) {
		return
	}
	name, ok := playbackFileName(c)
	if !ok {
		return
	}

	file, err := h.playbackService.GetSubtitle(c.Request.Context(), dto.GetPlaybackSubtitleParams{
		VideoCollection: query.VideoCollection,
		Path:            query.Path,
		SHA:             query.SHA,
		Name:            name,
		Format:          query.Format,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	defer file.Reader.Close()

	outFmt := query.Format
	if outFmt == "" {
		mimeType, err := guessMimeType(name, file.Reader)
		if err != nil {
			mid.Fail(c, err)
			return
		}

		if mimeType == "" {
			mimeType = "text/plain"
		}
		c.DataFromReader(http.StatusOK, -1, mimeType, file.Reader, nil)
		return
	}

	outExt := fmt.Sprintf(".%s", outFmt)
	pr, pw := io.Pipe()
	err = playback.ConvertSubtitle(c.Request.Context(),
		filepath.Ext(name),
		file.Reader,
		outExt,
		pw)
	if err == astisub.ErrInvalidExtension {
		mid.Fail(c, apperr.ErrPlaybackSubtitleUnsupported.Wrap(err))
		return
	} else if err != nil {
		mid.Fail(c, err)
		return
	}
	c.DataFromReader(http.StatusOK, -1, mime.TypeByExtension(outExt), pr, nil)
}

func (h *Handler) GetPlaybackAttachment(c *gin.Context) {
	var query dto.GetPlaybackAttachmentQuery
	if !bindQuery(c, &query) {
		return
	}
	name, ok := playbackFileName(c)
	if !ok {
		return
	}

	file, err := h.playbackService.GetAttachment(c.Request.Context(), dto.GetPlaybackAttachmentParams{
		VideoCollection: query.VideoCollection,
		Path:            query.Path,
		SHA:             query.SHA,
		Name:            name,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	defer file.Reader.Close()

	mimeType, err := guessMimeType(name, file.Reader)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.DataFromReader(http.StatusOK, -1, mimeType, file.Reader, nil)
}

func playbackFileName(c *gin.Context) (string, bool) {
	name := c.Param("name")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || path.Clean(name) != name {
		mid.Fail(c, apperr.ErrInvalidParams)
		return "", false
	}
	return name, true
}

func guessMimeType(path string, content any) (string, error) {
	mimeType := ""

	ext := filepath.Ext(path)
	if ext != "" {
		if mimeType = mime.TypeByExtension(ext); mimeType != "" {
			return mimeType, nil
		}
	}

	if reader, ok := content.(io.ReadSeeker); ok {
		var buf [512]byte
		n, _ := io.ReadFull(reader, buf[:])
		mimeType = http.DetectContentType(buf[:n])

		_, err := reader.Seek(0, io.SeekStart)
		if err != nil {
			return "", fmt.Errorf("mime type guesser failed to seek to beginning of file: %w", err)
		}
	}

	return mimeType, nil
}
