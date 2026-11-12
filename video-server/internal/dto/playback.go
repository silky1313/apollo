package dto

import "io"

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
}

type GetPlaybackSubtitleQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"` // 视频文件的path
	SHA             string `form:"sha" binding:"required,len=40,hexadecimal"`
	Format          string `form:"format" binding:"omitempty,oneof=vtt srt ass ssa ttml stl ts"` // web端需要的格式
}

type GetPlaybackSubtitleParams struct {
	VideoCollection string
	Path            string
	SHA             string
	Name            string
	Format          string
}

type GetPlaybackAttachmentQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path" binding:"required"`
	SHA             string `form:"sha" binding:"required,len=40,hexadecimal"`
}

type GetPlaybackAttachmentParams struct {
	VideoCollection string
	Path            string
	SHA             string
	Name            string
}

// OpenedPlaybackFileResult 是字幕或附件内容。Format 非空时，Reader 已是转换后的内容。
type OpenedPlaybackFileResult struct {
	Reader io.ReadCloser
}
