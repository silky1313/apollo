package dto

import "time"

const (
	finishedRemainSec = 30
	finishedRatio     = 0.99
	minResumeSec      = 5
	barelyWatchedSec  = 30
)

type UpdateHistory struct {
	UserID          uint64
	VideoCollection string
	Path            string
	PositionSec     float64
	DurationSec     float64
	Ended           bool
}

type Record struct {
	UserID          uint64    `json:"-"`
	VideoCollection string    `json:"collection"`
	Path            string    `json:"path"`
	PositionSec     float64   `json:"positionSec"`
	DurationSec     float64   `json:"durationSec"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

func (r *Record) Finished() bool {
	if r.DurationSec <= 0 {
		return false
	}
	return r.DurationSec-r.PositionSec < finishedRemainSec || r.PositionSec/r.DurationSec >= finishedRatio
}

func (r *Record) BarelyWatched() bool {
	return !r.Finished() && r.PositionSec < barelyWatchedSec
}

func (r *Record) ResumeSec() float64 {
	if r.Finished() || r.PositionSec < minResumeSec {
		return 0
	}
	return r.PositionSec
}

type WatchingItem struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	Position        string `json:"position"`
	Duration        string `json:"duration"`
	CreatedAt       string `json:"createdAt"`
}

type FinishedItem struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	CreatedAt       string `json:"createdAt"`
}

type BarelyItem struct {
	VideoCollection string `json:"collection"`
	Path            string `json:"path"`
	CreatedAt       string `json:"createdAt"`
}

type VideoViewHistory struct {
	Watching      []WatchingItem `json:"watching"`
	Finished      []FinishedItem `json:"finished"`
	BarelyWatched []BarelyItem   `json:"barelyWatched"`
}
