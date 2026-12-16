package dto

import (
	"io"
	"os"
	"sync"
)

type GetMediaInfoQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"`
}

type GetMediaInfoParams struct {
	VideoCollection string
	Path            string
}

type MediaVersionsResult struct {
	Info      int32 `json:"info"`      // 整体版本
	Extract   int32 `json:"extract"`   // 字幕附件的提取版本
	Keyframes int32 `json:"keyframes"` // 关键帧版本
}

type MediaVideoResult struct {
	Index     uint32  `json:"index"`
	Title     *string `json:"title"`
	Language  *string `json:"language"`
	Codec     string  `json:"codec"`
	MIMECodec *string `json:"mimeCodec"`
	Width     uint32  `json:"width"`
	Height    uint32  `json:"height"`
	Bitrate   uint32  `json:"bitrate"`
	IsDefault bool    `json:"isDefault"`
	// Keyframes 是这条视频轨的运行时关键帧，不进入接口响应。
	Keyframes *Keyframe `json:"-"`
}

type MediaAudioResult struct {
	Index     uint32  `json:"index"`
	Title     *string `json:"title"`
	Language  *string `json:"language"`
	Codec     string  `json:"codec"`
	MIMECodec *string `json:"mimeCodec"`
	Channels  int     `json:"channels"`
	Bitrate   uint32  `json:"bitrate"`
	IsDefault bool    `json:"isDefault"`
	// Keyframes 是这条音轨的运行时关键帧，不进入接口响应。
	Keyframes *Keyframe `json:"-"`
}

type MediaSubtitleResult struct {
	Index             *uint32 `json:"index"`
	Title             *string `json:"title"`
	Language          *string `json:"language"`
	Codec             string  `json:"codec"`
	Extension         *string `json:"extension"`
	IsDefault         bool    `json:"isDefault"`
	IsForced          bool    `json:"isForced"`
	IsHearingImpaired bool    `json:"isHearingImpaired"`
	IsExternal        bool    `json:"isExternal"`
	Path              *string `json:"path"`
	Link              *string `json:"link"`
}

type MediaChapterTypeResult string

const (
	MediaChapterContent MediaChapterTypeResult = "content"
	MediaChapterRecap   MediaChapterTypeResult = "recap"
	MediaChapterIntro   MediaChapterTypeResult = "intro"
	MediaChapterCredits MediaChapterTypeResult = "credits"
	MediaChapterPreview MediaChapterTypeResult = "preview"
)

type MediaChapterResult struct {
	StartTime float32                `json:"startTime"`
	EndTime   float32                `json:"endTime"`
	Name      string                 `json:"name"`
	Type      MediaChapterTypeResult `json:"type"`
}

type MediaInfoResult struct {
	Collection string                `json:"collection"`
	Path       string                `json:"path"`
	SHA        string                `json:"sha"`
	Extension  string                `json:"extension"`
	MIMECodec  *string               `json:"mimeCodec"`
	Size       int64                 `json:"size"`
	Duration   float64               `json:"duration"`
	Container  *string               `json:"container"`
	Versions   MediaVersionsResult   `json:"versions"`
	Videos     []MediaVideoResult    `json:"videos"`
	Audios     []MediaAudioResult    `json:"audios"`
	Subtitles  []MediaSubtitleResult `json:"subtitles"`
	Fonts      []string              `json:"fonts"`
	Chapters   []MediaChapterResult  `json:"chapters"`
	// SourcePath 是关键帧分析用的绝对路径，不进入接口响应。
	SourcePath string `json:"-"`
	sync.Mutex `json:"-"`
}

type GetPlaybackSubtitleQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"`                                      // 视频文件的path
	Format          string `form:"format" binding:"omitempty,oneof=vtt srt ass ssa ttml stl ts"` // web端需要的格式
}

type GetPlaybackSubtitleParams struct {
	VideoCollection string
	Path            string
	Name            string
	Format          string
}

type GetPlaybackAttachmentQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"`
}

type GetPlaybackAttachmentParams struct {
	VideoCollection string
	Path            string
	Name            string
}

// OpenedPlaybackFileResult 是字幕或附件内容。字幕 Format 非空时，Reader 已是转换后的内容。
type OpenedPlaybackFileResult struct {
	Reader io.ReadCloser
}

// OpenedPlaybackSegmentResult 是已打开的分片。Info 来自文件的 Stat。
type OpenedPlaybackSegmentResult struct {
	Reader io.ReadCloser
	Info   os.FileInfo
}

// PlaybackQuery 是 master、index 和分片共用的查询参数。
type PlaybackQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"`
	ClientID        string `form:"clientId"`
}

func (q PlaybackQuery) BaseParams(userID uint64) GetPlaybackBaseParams {
	return GetPlaybackBaseParams{
		VideoCollection: q.VideoCollection,
		Path:            q.Path,
		ClientID:        q.ClientID,
		UserID:          userID,
	}
}

type GetPlaybackBaseParams struct {
	VideoCollection string
	Path            string
	ClientID        string
	UserID          uint64
}

type GetMasterParams struct {
	GetPlaybackBaseParams
}

type GetVideoIndexParams struct {
	GetPlaybackBaseParams
	Video   uint32
	Quality string
}

type GetAudioIndexParams struct {
	GetPlaybackBaseParams
	Audio   uint32
	Quality string
}

type GetVideoSegmentParams struct {
	GetPlaybackBaseParams
	Video   uint32
	Quality string
	Init    bool
	Segment int32
}

type GetAudioSegmentParams struct {
	GetPlaybackBaseParams
	Audio   uint32
	Quality string
	Init    bool
	Segment int32
}

type PlaybackStreamStatusResult struct {
	Name       string                          `json:"name"`
	Collection string                          `json:"collection"`
	Path       string                          `json:"path"`
	Duration   float64                         `json:"duration"`
	Videos     []PlaybackTranscodeStatusResult `json:"videos"`
	Audios     []PlaybackTranscodeStatusResult `json:"audios"`
	Viewers    []PlaybackViewerStatusResult    `json:"viewers"`
}

type PlaybackTranscodeStatusResult struct {
	Index   uint32                    `json:"index"`
	Quality string                    `json:"quality"`
	Heads   []PlaybackHeadRangeResult `json:"heads"`
}

type PlaybackHeadRangeResult struct {
	Start     float64 `json:"start"` // 秒
	End       float64 `json:"end"`
	StartHead int32   `json:"startHead"`
	EndHead   int32   `json:"endHead"`
	IsRunning bool    `json:"isRunning"`
}

type PlaybackViewerStatusResult struct {
	ClientID string                     `json:"clientId"` // 只做列表 key，页面不展示
	UserID   uint64                     `json:"-"`
	Username string                     `json:"username"`
	Progress *float64                   `json:"progress"` // 秒，没有分片时为 null
	Video    *PlaybackViewerTrackResult `json:"video"`
	Audio    *PlaybackViewerTrackResult `json:"audio"`
}

type PlaybackViewerTrackResult struct {
	Index   uint32 `json:"index"`
	Quality string `json:"quality"`
	Head    int32  `json:"head"`
}
