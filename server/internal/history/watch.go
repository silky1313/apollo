package history

import (
	"context"
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
)

const (
	maxWatchingInPrompt = 30
	maxFinishedInPrompt = 50
	maxBarelyInPrompt   = 20
)

// WatchContext 把当前用户的播放记录整理成提示词，只保留片库里仍然存在的文件。
func (s *Service) WatchContext(ctx context.Context, userID uint64) string {
	recs, err := s.List(ctx, userID)
	if err != nil {
		logrus.WithError(err).WithField("user_id", userID).Warn("load playback for prompt")
		return ""
	}

	var watching, finished, barely []string
	for i := range recs {
		rec := &recs[i]
		if s.checkVideoFile(rec.Path) != nil {
			continue
		}
		day := rec.LastOpenedAt.Local().Format("2006-01-02")
		switch {
		case rec.Finished():
			if len(finished) < maxFinishedInPrompt {
				finished = append(finished, fmt.Sprintf("- %s  上次 %s", rec.Path, day))
			}
		case rec.BarelyWatched():
			if len(barely) < maxBarelyInPrompt {
				barely = append(barely, fmt.Sprintf("- %s  打开 %d 次  上次 %s", rec.Path, rec.OpenCount, day))
			}
		default:
			if len(watching) < maxWatchingInPrompt {
				watching = append(watching, fmt.Sprintf("- %s  上次看到 %s / 共 %s  上次 %s",
					rec.Path, formatSeconds(rec.PositionSec), formatSeconds(rec.DurationSec), day))
			}
		}
	}

	var sb strings.Builder
	sb.WriteString("\n当前用户的观影记录：\n")
	if len(watching)+len(finished)+len(barely) == 0 {
		sb.WriteString("  (暂无)\n")
		return sb.String()
	}
	writeSection(&sb, "正在看", watching)
	writeSection(&sb, "已看完", finished)
	writeSection(&sb, "点开未看", barely)
	return sb.String()
}

func writeSection(sb *strings.Builder, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	sb.WriteString(title + "：\n")
	for _, l := range lines {
		sb.WriteString(l + "\n")
	}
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
