package playback

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
)

func TestAudioTranscodeArgs(t *testing.T) {
	as := &AudioStream{
		Stream:  Stream{file: &FileStream{out: "/tmp/out"}},
		audio:   &dto.MediaAudioResult{Index: 1},
		quality: audioOriginal,
	}
	if got := strings.Join(as.getTranscodeArgs("unused"), " "); got != "-map 0:a:1 -c:a copy" {
		t.Fatalf("original args = %s", got)
	}
	if as.getFlags() != AudioF|CopyF {
		t.Fatalf("original flags = %d", as.getFlags())
	}
	if got := as.getOutPath(3); got != "/tmp/out/segment-a1-original-3-%d.mp4" {
		t.Fatalf("out path = %s", got)
	}
	if got := as.getInitPath(3); got != "/tmp/out/init-a1-original-3.mp4" {
		t.Fatalf("init path = %s", got)
	}

	as.quality = audio128k
	got := strings.Join(as.getTranscodeArgs("unused"), " ")
	for _, part := range []string{"-map 0:a:1", "-ac 2", "-b:a 128000", "-c:a aac"} {
		if !strings.Contains(got, part) {
			t.Fatalf("128k args missing %q\n%s", part, got)
		}
	}
	if as.getFlags() != AudioF {
		t.Fatalf("128k flags = %d", as.getFlags())
	}
}

func TestAudioStreamMissingTrack(t *testing.T) {
	fs := &FileStream{
		service: &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()},
		Info: &dto.MediaInfoResult{
			Audios: []dto.MediaAudioResult{{Index: 0}},
		},
		audios: cmap.New[AudioKey, *AudioStream](),
	}
	_, err := fs.GetAudioIndex(context.Background(), 4, audioOriginal, "q")
	var target *apperr.Error
	if !errors.As(err, &target) || target.Status != http.StatusBadRequest || !errors.Is(err, apperr.ErrInvalidParams) {
		t.Fatalf("err = %v", err)
	}
}
