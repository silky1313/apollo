package dto

import "time"

type UpdateVideoViewHistoryRequest struct {
	VideoCollection string  `json:"collection" binding:"required"`
	Path            string  `json:"path" binding:"required"`
	PositionSec     float64 `json:"positionSec" binding:"gte=0"`
	DurationSec     float64 `json:"durationSec" binding:"gt=0"`
	Ended           bool    `json:"ended"`
}

type UpdateVideoViewHistoryParams struct {
	UserID          uint64
	VideoCollection string
	Path            string
	PositionSec     float64
	DurationSec     float64
	Ended           bool
}

type VideoViewProgressResult struct {
	UserID          uint64    `json:"-"`
	VideoCollection string    `json:"collection"`
	Path            string    `json:"path"`
	PositionSec     float64   `json:"positionSec"`
	DurationSec     float64   `json:"durationSec"`
	ResumeSec       float64   `json:"resumeSec"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type WatchingVideoResult struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	Position        string `json:"position"`
	Duration        string `json:"duration"`
	CreatedAt       string `json:"createdAt"`
}

type FinishedVideoResult struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	CreatedAt       string `json:"createdAt"`
}

type BarelyWatchedVideoResult struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	CreatedAt       string `json:"createdAt"`
}

type VideoViewHistoryResult struct {
	Watching      []WatchingVideoResult      `json:"watching"`
	Finished      []FinishedVideoResult      `json:"finished"`
	BarelyWatched []BarelyWatchedVideoResult `json:"barelyWatched"`
}

type VideoViewHistoryQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
}
