package handler

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

const playbackInitSegment = "init.mp4"

var playbackClientIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var playbackVideoQualities = map[string]struct{}{
	"original":  {},
	"transcode": {},
	"240p":      {},
	"360p":      {},
	"480p":      {},
	"720p":      {},
	"1080p":     {},
	"1440p":     {},
	"4k":        {},
	"8k":        {},
}

var playbackAudioQualities = map[string]struct{}{
	"original": {},
	"128k":     {},
	"192k":     {},
	"256k":     {},
	"320k":     {},
	"512k":     {},
}

func (h *Handler) GetMaster(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetMaster(c.Request.Context(), dto.GetMasterParams{
		GetPlaybackBaseParams: query.BaseParams(),
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/vnd.apple.mpegurl", []byte(playlist))
}

func (h *Handler) GetVideoIndex(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}
	video, ok := playbackTrackIndex(c, "video")
	if !ok {
		return
	}
	quality, ok := playbackQuality(c, playbackVideoQualities)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetVideoIndex(c.Request.Context(), dto.GetVideoIndexParams{
		GetPlaybackBaseParams: query.BaseParams(),
		Video:                 video,
		Quality:               quality,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/vnd.apple.mpegurl", []byte(playlist))
}

func (h *Handler) GetAudioIndex(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}
	audio, ok := playbackTrackIndex(c, "audio")
	if !ok {
		return
	}
	quality, ok := playbackQuality(c, playbackAudioQualities)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetAudioIndex(c.Request.Context(), dto.GetAudioIndexParams{
		GetPlaybackBaseParams: query.BaseParams(),
		Audio:                 audio,
		Quality:               quality,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.Data(http.StatusOK, "application/vnd.apple.mpegurl", []byte(playlist))
}

func (h *Handler) GetVideoSegment(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}
	video, ok := playbackTrackIndex(c, "video")
	if !ok {
		return
	}
	quality, ok := playbackQuality(c, playbackVideoQualities)
	if !ok {
		return
	}
	init, segment, ok := playbackChunk(c)
	if !ok {
		return
	}

	opened, err := h.playbackService.GetVideoSegment(c.Request.Context(), dto.GetVideoSegmentParams{
		GetPlaybackBaseParams: query.BaseParams(),
		Video:                 video,
		Quality:               quality,
		Init:                  init,
		Segment:               segment,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	writePlaybackSegment(c, opened)
}

func (h *Handler) GetAudioSegment(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}
	audio, ok := playbackTrackIndex(c, "audio")
	if !ok {
		return
	}
	quality, ok := playbackQuality(c, playbackAudioQualities)
	if !ok {
		return
	}
	init, segment, ok := playbackChunk(c)
	if !ok {
		return
	}

	opened, err := h.playbackService.GetAudioSegment(c.Request.Context(), dto.GetAudioSegmentParams{
		GetPlaybackBaseParams: query.BaseParams(),
		Audio:                 audio,
		Quality:               quality,
		Init:                  init,
		Segment:               segment,
	})
	if err != nil {
		mid.Fail(c, err)
		return
	}
	writePlaybackSegment(c, opened)
}

func writePlaybackSegment(c *gin.Context, segment *dto.OpenedPlaybackSegmentResult) {
	if segment == nil || segment.Reader == nil || segment.Info == nil {
		mid.Fail(c, fmt.Errorf("playback segment is incomplete"))
		return
	}
	defer segment.Reader.Close()
	seeker, ok := segment.Reader.(io.ReadSeeker)
	if !ok {
		mid.Fail(c, fmt.Errorf("playback segment is not seekable"))
		return
	}
	http.ServeContent(c.Writer, c.Request, segment.Info.Name(), segment.Info.ModTime(), seeker)
}

func bindPlaybackQuery(c *gin.Context) (dto.PlaybackQuery, bool) {
	var query dto.PlaybackQuery
	if !bindQuery(c, &query) {
		return dto.PlaybackQuery{}, false
	}
	if query.ClientID == "" {
		query.ClientID = c.GetHeader("X-CLIENT-ID")
	}
	if !playbackClientIDPattern.MatchString(query.ClientID) {
		mid.Fail(c, apperr.ErrPlaybackInvalidClientID)
		return dto.PlaybackQuery{}, false
	}
	return query, true
}

func playbackTrackIndex(c *gin.Context, name string) (uint32, bool) {
	index, err := strconv.ParseUint(c.Param(name), 10, 32)
	if err != nil {
		mid.Fail(c, apperr.ErrInvalidParams)
		return 0, false
	}
	return uint32(index), true
}

func playbackQuality(c *gin.Context, allowed map[string]struct{}) (string, bool) {
	quality := c.Param("quality")
	if _, ok := allowed[quality]; !ok {
		mid.Fail(c, apperr.ErrPlaybackInvalidQuality)
		return "", false
	}
	return quality, true
}

func playbackChunk(c *gin.Context) (bool, int32, bool) {
	name := c.Param("chunk")
	if name == playbackInitSegment {
		return true, 0, true
	}
	var segment int32
	if _, err := fmt.Sscanf(name, "segment-%d.mp4", &segment); err != nil || segment < 0 || fmt.Sprintf("segment-%d.mp4", segment) != name {
		mid.Fail(c, apperr.ErrInvalidParams)
		return false, 0, false
	}
	return false, segment, true
}
