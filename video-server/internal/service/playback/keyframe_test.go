package playback

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
)

func TestGetVideoKeyframesReleasesFirstBatch(t *testing.T) {
	dir := t.TempDir()
	signal := filepath.Join(dir, "more")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' '0.000000,K__' '1.000000,__' '2.000000,K__' '6.000000,K_'\nwhile [ ! -f %q ]; do sleep 0.01; done\nprintf '%%s\\n' '10.000000,K__' 'N/A,K__' '12.000000,K__'\n", signal)
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	done := make(chan error, 1)
	go func() {
		done <- getVideoKeyframes(context.Background(), filepath.Join(dir, "video.mkv"), 0, kf)
	}()

	released := make(chan struct{})
	go func() {
		kf.Info.Ready.Wait()
		close(released)
	}()
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("first batch was not released")
	}
	length, isDone := kf.Length()
	if length != 3 || isDone {
		t.Fatalf("after first batch length=%d done=%v", length, isDone)
	}

	if err := os.WriteFile(signal, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	payload, err := encodeKeyframes(kf.Keyframes)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "[0,2,6,10]" {
		t.Fatalf("keyframes = %s", payload)
	}
	if _, isDone := kf.Length(); !isDone {
		t.Fatal("finished keyframes were not marked done")
	}
}

func TestProbeVideoKeyframesFiltersPackets(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' '0.000000,K__' '1.500000,__' '2.000000,K__' '6.000000,K__' '10.000000,K__' 'N/A,K__' '12.000000,K__'\n"
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	if err := getVideoKeyframes(context.Background(), filepath.Join(dir, "video.mkv"), 0, kf); err != nil {
		t.Fatal(err)
	}
	payload, err := encodeKeyframes(kf.Keyframes)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "[0,2,6,10]" {
		t.Fatalf("keyframes = %s", payload)
	}
}

func TestKeyframesForSharesOneProbe(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	script := fmt.Sprintf("#!/bin/sh\necho x >> %q\nprintf '%%s\\n' '0.000000,K__' '2.000000,K__' '6.000000,K__'\n", counter)
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	fs := &FileStream{
		Info: &dto.MediaInfoResult{
			SHA:        "abc",
			Duration:   12,
			SourcePath: filepath.Join(dir, "video.mkv"),
			Videos:     []dto.MediaVideoResult{{Index: 0}},
		},
	}
	service := &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()}

	var first, second *dto.Keyframe
	var firstErr, secondErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		first, firstErr = service.getKeyframes(context.Background(), fs, true, 0)
	}()
	go func() {
		defer wg.Done()
		second, secondErr = service.getKeyframes(context.Background(), fs, true, 0)
	}()
	wg.Wait()
	if firstErr != nil || secondErr != nil {
		t.Fatalf("getKeyframes errors: %v %v", firstErr, secondErr)
	}
	if first == nil || first != second {
		t.Fatalf("keyframes = %p %p", first, second)
	}
	first.Info.Ready.Wait()
	count, err := os.ReadFile(counter)
	if err != nil {
		t.Fatal(err)
	}
	if string(count) != "x\n" {
		t.Fatalf("ffprobe runs = %q", count)
	}
}

func TestProbeFailureReleasesWaiter(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\necho fail >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	fs := &FileStream{
		Info: &dto.MediaInfoResult{
			SHA:        "abc",
			Duration:   12,
			SourcePath: filepath.Join(dir, "video.mkv"),
			Videos:     []dto.MediaVideoResult{{Index: 0}},
		},
		videos: cmap.New[VideoKey, *VideoStream](),
	}
	fs.service = &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()}
	playlist, err := fs.GetVideoIndex(context.Background(), 0, videoOriginal, "q")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(playlist, "#EXTM3U") || strings.Contains(playlist, "#EXT-X-ENDLIST") {
		t.Fatalf("playlist =\n%s", playlist)
	}
}

func TestMediaInfoResultUsesStoredKeyframes(t *testing.T) {
	result, err := mediaInfoResultFromDAO(&dao.MediaInfoAggregate{
		Videos: []dao.MediaVideo{
			{Index: 0, Keyframes: []byte(`[0,4,8]`)},
			{Index: 1, Keyframes: nil},
			{Index: 2, Keyframes: []byte(`null`)},
		},
	}, "电影")
	if err != nil {
		t.Fatal(err)
	}
	kf := result.Videos[0].Keyframes
	if kf == nil {
		t.Fatal("stored keyframes were not seeded")
	}
	payload, err := encodeKeyframes(kf.Keyframes)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "[0,4,8]" {
		t.Fatalf("keyframes = %s", payload)
	}
	if _, isDone := kf.Length(); !isDone {
		t.Fatal("stored keyframes were not marked done")
	}
	if result.Videos[1].Keyframes != nil || result.Videos[2].Keyframes != nil {
		t.Fatal("empty keyframes were seeded")
	}
}
