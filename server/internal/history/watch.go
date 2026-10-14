package history

import (
	"context"
	"fmt"
)

const (
	maxWatchingInPrompt = 30
	maxFinishedInPrompt = 50
	maxBarelyInPrompt   = 20
)

type WatchingItem struct {
	Path       string `json:"path"`
	Position   string `json:"position"`
	Duration   string `json:"duration"`
	LastOpened string `json:"lastOpened"`
}

type FinishedItem struct {
	Path       string `json:"path"`
	LastOpened string `json:"lastOpened"`
}

type BarelyItem struct {
	Path       string `json:"path"`
	OpenCount  uint32 `json:"openCount"`
	LastOpened string `json:"lastOpened"`
}

// AgentHistory 是给推荐工具的三类记录。不在片库里的 path 不出现。
type AgentHistory struct {
	Watching      []WatchingItem `json:"watching"`
	Finished      []FinishedItem `json:"finished"`
	BarelyWatched []BarelyItem   `json:"barelyWatched"`
}

// AgentHistory 读取并分类当前用户的记录。读表失败返回错误。
func (s *Service) AgentHistory(ctx context.Context, userID uint64) (AgentHistory, error) {
	recs, err := s.List(ctx, userID)
	if err != nil {
		return AgentHistory{}, err
	}
	return s.groupHistory(recs), nil
}

func (s *Service) groupHistory(recs []Record) AgentHistory {
	return classifyRecords(recs, func(path string) bool {
		return s.checkVideoFile(path) == nil
	})
}

func classifyRecords(recs []Record, keep func(path string) bool) AgentHistory {
	out := AgentHistory{
		Watching:      make([]WatchingItem, 0),
		Finished:      make([]FinishedItem, 0),
		BarelyWatched: make([]BarelyItem, 0),
	}
	for i := range recs {
		rec := &recs[i]
		if !keep(rec.Path) {
			continue
		}
		day := rec.LastOpenedAt.Local().Format("2006-01-02")
		switch {
		case rec.Finished():
			if len(out.Finished) < maxFinishedInPrompt {
				out.Finished = append(out.Finished, FinishedItem{Path: rec.Path, LastOpened: day})
			}
		case rec.BarelyWatched():
			if len(out.BarelyWatched) < maxBarelyInPrompt {
				out.BarelyWatched = append(out.BarelyWatched, BarelyItem{Path: rec.Path, OpenCount: rec.OpenCount, LastOpened: day})
			}
		default:
			if len(out.Watching) < maxWatchingInPrompt {
				out.Watching = append(out.Watching, WatchingItem{
					Path:       rec.Path,
					Position:   formatSeconds(rec.PositionSec),
					Duration:   formatSeconds(rec.DurationSec),
					LastOpened: day,
				})
			}
		}
	}
	return out
}

// formatSeconds 把 344 格式化为「5分44秒」。
func formatSeconds(sec float64) string {
	total := int(sec)
	h, m, s := total/3600, total%3600/60, total%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d小时%d分%d秒", h, m, s)
	case m > 0:
		return fmt.Sprintf("%d分%d秒", m, s)
	default:
		return fmt.Sprintf("%d秒", s)
	}
}
