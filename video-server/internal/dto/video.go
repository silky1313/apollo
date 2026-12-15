package dto

import (
	"io"
	"time"
)

type VideoQuery struct {
	VideoCollection string `form:"collection" binding:"required"`
	Path            string `form:"path"`
}

type VideoResult struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Path     string    `json:"path"`
	IsDir    bool      `json:"isDir"`
}

type VideoSearchQuery struct {
	Query string `form:"query" binding:"required,min=1"`
	Limit int    `form:"limit"`
}

type VideoSearchResult struct {
	VideoCollectionName string `json:"collectionName"`
	Path                string `json:"path"`
	Name                string `json:"name"`
	Size                int64  `json:"size"`
	IsDir               bool   `json:"isDir"`
}

type SubtitleResult struct {
	Path string
	Data []byte
}

type OpenedMediaResult struct {
	Reader io.ReadSeekCloser
	Path   string
	Size   int64
}
