package handler

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
	"github.com/silky1313/apollo/video-server/internal/service/playback"
)

const playbackInitSegment = "init.mp4"

var playbackClientIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (h *Handler) GetMaster(c *gin.Context) {
	query, ok := bindPlaybackQuery(c)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetMaster(c.Request.Context(), dto.GetMasterParams{
		GetPlaybackBaseParams: query.BaseParams(mid.UserID(c)),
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
	quality, ok := playbackQuality(c, playback.ValidVideoQuality)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetVideoIndex(c.Request.Context(), dto.GetVideoIndexParams{
		GetPlaybackBaseParams: query.BaseParams(mid.UserID(c)),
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
	quality, ok := playbackQuality(c, playback.ValidAudioQuality)
	if !ok {
		return
	}

	playlist, err := h.playbackService.GetAudioIndex(c.Request.Context(), dto.GetAudioIndexParams{
		GetPlaybackBaseParams: query.BaseParams(mid.UserID(c)),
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
	quality, ok := playbackQuality(c, playback.ValidVideoQuality)
	if !ok {
		return
	}
	init, segment, ok := playbackChunk(c)
	if !ok {
		return
	}

	opened, err := h.playbackService.GetVideoSegment(c.Request.Context(), dto.GetVideoSegmentParams{
		GetPlaybackBaseParams: query.BaseParams(mid.UserID(c)),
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
	quality, ok := playbackQuality(c, playback.ValidAudioQuality)
	if !ok {
		return
	}
	init, segment, ok := playbackChunk(c)
	if !ok {
		return
	}

	opened, err := h.playbackService.GetAudioSegment(c.Request.Context(), dto.GetAudioSegmentParams{
		GetPlaybackBaseParams: query.BaseParams(mid.UserID(c)),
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

func (h *Handler) ListSettingsStreams(c *gin.Context) {
	streams := h.playbackService.ListRunningStreams()
	// nil slice 会编成 null，没有播放时要返回 []。
	if streams == nil {
		streams = []dto.PlaybackStreamStatusResult{}
	}
	names, err := h.users.ListUsernames(c.Request.Context(), playbackStreamUserIDs(streams))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	for i := range streams {
		viewers := streams[i].Viewers
		for j := range viewers {
			name, ok := names[viewers[j].UserID]
			if !ok {
				name = strconv.FormatUint(viewers[j].UserID, 10)
			}
			viewers[j].Username = name
		}
		// 服务端只按 UserID 排，用户名补齐后再按用户名和 clientId 排。
		sort.Slice(viewers, func(a, b int) bool {
			if viewers[a].Username != viewers[b].Username {
				return viewers[a].Username < viewers[b].Username
			}
			return viewers[a].ClientID < viewers[b].ClientID
		})
	}
	c.JSON(http.StatusOK, streams)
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

func playbackQuality(c *gin.Context, valid func(string) bool) (string, bool) {
	quality := c.Param("quality")
	if !valid(quality) {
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

func playbackStreamUserIDs(streams []dto.PlaybackStreamStatusResult) []uint64 {
	seen := make(map[uint64]struct{})
	ids := make([]uint64, 0)
	for _, stream := range streams {
		for _, viewer := range stream.Viewers {
			if viewer.UserID == 0 {
				continue
			}
			if _, ok := seen[viewer.UserID]; ok {
				continue
			}
			seen[viewer.UserID] = struct{}{}
			ids = append(ids, viewer.UserID)
		}
	}
	return ids
}
