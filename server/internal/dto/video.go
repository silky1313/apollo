package dto

import "time"

type VideoCollection struct {
	Name string `json:"name"`
}

type FileInfo struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Path     string    `json:"path"`
	IsDir    bool      `json:"isDir"`
}

type VideoHit struct {
	VideoCollectionName string `json:"collectionName"`
	Path                string `json:"path"`
	Name                string `json:"name"`
	Size                int64  `json:"size"`
}

type Subtitle struct {
	Path string
	Data []byte
}
