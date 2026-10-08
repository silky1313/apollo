package history

import (
	"errors"
	"testing"
)

func TestNormalizeProgress(t *testing.T) {
	cases := []struct {
		name               string
		position, duration float64
		ended              bool
		want               float64
		wantErr            string
	}{
		{"mid movie", 344, 6120, false, 344, ""},
		{"clamp overrun", 102, 100, false, 100, ""},
		{"ended", 10, 100, true, 100, ""},
		{"too far", 106, 100, false, 0, "positionSec out of range"},
	}
	for _, c := range cases {
		got, err := normalizeProgress(c.position, c.duration, c.ended)
		if c.wantErr != "" {
			var input InputError
			if !errors.As(err, &input) || input.Error() != c.wantErr {
				t.Errorf("%s: err = %v, want %s", c.name, err, c.wantErr)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v; want %v", c.name, got, err, c.want)
		}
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
