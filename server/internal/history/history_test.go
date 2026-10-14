package history

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestNormalizeProgress(t *testing.T) {
	cases := []struct {
		name               string
		position, duration float64
		ended              bool
		want               float64
		wantErr            error
	}{
		{"mid movie", 344, 6120, false, 344, nil},
		{"clamp overrun", 102, 100, false, 100, nil},
		{"ended", 10, 100, true, 100, nil},
		{"too far", 106, 100, false, 0, ErrPositionOutOfRange},
	}
	for _, c := range cases {
		got, err := normalizeProgress(c.position, c.duration, c.ended)
		if c.wantErr != nil {
			if !errors.Is(err, c.wantErr) {
				t.Errorf("%s: err = %v, want %v", c.name, err, c.wantErr)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

func TestClassifyRecords(t *testing.T) {
	// gone 放在正在看的最前；没丢掉的话会占住第一条。
	recs := []Record{{Path: "gone.mp4", PositionSec: 100, DurationSec: 1000}}
	for i := 0; i < 51; i++ {
		recs = append(recs, Record{Path: fmt.Sprintf("done-%02d.mp4", i), PositionSec: 900, DurationSec: 1000, LastOpenedAt: time.Unix(int64(1000-i), 0)})
	}
	for i := 0; i < 31; i++ {
		recs = append(recs, Record{Path: fmt.Sprintf("watch-%02d.mp4", i), PositionSec: 100, DurationSec: 1000, LastOpenedAt: time.Unix(int64(500-i), 0)})
	}
	for i := 0; i < 21; i++ {
		recs = append(recs, Record{Path: fmt.Sprintf("open-%02d.mp4", i), PositionSec: 1, DurationSec: 1000, OpenCount: 2, LastOpenedAt: time.Unix(int64(100-i), 0)})
	}
	got := classifyRecords(recs, func(path string) bool { return path != "gone.mp4" })
	if len(got.Finished) != maxFinishedInPrompt || got.Finished[0].Path != "done-00.mp4" || got.Finished[49].Path != "done-49.mp4" {
		t.Fatalf("finished = %d %+v", len(got.Finished), got.Finished)
	}
	if len(got.Watching) != maxWatchingInPrompt || got.Watching[0].Path != "watch-00.mp4" || got.Watching[0].Position != "1分40秒" {
		t.Fatalf("watching = %+v", got.Watching)
	}
	if len(got.BarelyWatched) != maxBarelyInPrompt || got.BarelyWatched[0].OpenCount != 2 || got.BarelyWatched[0].Path != "open-00.mp4" {
		t.Fatalf("barely = %+v", got.BarelyWatched)
	}
}

func TestRecordState(t *testing.T) {
	cases := []struct {
		name               string
		position, duration float64
		finished, barely   bool
		resume             float64
	}{
		{"no progress yet", 0, 0, false, true, 0},
		{"just started", 3, 6120, false, true, 0},
		{"short peek", 20, 6120, false, true, 20},
		{"mid movie", 344, 6120, false, false, 344},
		{"90 percent", 5508, 6120, true, false, 0},
		{"credits", 6100, 6120, true, false, 0},
		{"ended", 6120, 6120, true, false, 0},
		{"short clip under 30s left", 10, 35, true, false, 0},
	}
	for _, c := range cases {
		r := Record{PositionSec: c.position, DurationSec: c.duration}
		if got := r.Finished(); got != c.finished {
			t.Errorf("%s: Finished() = %v, want %v", c.name, got, c.finished)
		}
		if got := r.BarelyWatched(); got != c.barely {
			t.Errorf("%s: BarelyWatched() = %v, want %v", c.name, got, c.barely)
		}
		if got := r.ResumeSec(); got != c.resume {
			t.Errorf("%s: ResumeSec() = %v, want %v", c.name, got, c.resume)
		}
	}
}
