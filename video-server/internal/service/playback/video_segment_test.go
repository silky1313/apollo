package playback

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
)

func TestVideoSegmentFiles(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}
	if !ffmpegSupportsHLSTimes(t) {
		t.Skip("ffmpeg is missing hls_times")
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "clip.mp4")
	generateSegmentClip(t, source)
	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	if err := getVideoKeyframes(context.Background(), source, 0, kf); err != nil {
		t.Fatal(err)
	}
	length, isDone := kf.Length()
	if !isDone || length < 2 {
		t.Fatalf("keyframes = %d done = %v", length, isDone)
	}

	fs := &FileStream{
		service: &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()},
		Info: &dto.MediaInfoResult{
			SHA:        "clip",
			SourcePath: source,
			Duration:   probeDuration(t, source),
			Videos: []dto.MediaVideoResult{{
				Index:     0,
				Width:     640,
				Height:    360,
				Keyframes: kf,
			}},
		},
		out:    filepath.Join(dir, "out"),
		videos: cmap.New[VideoKey, *VideoStream](),
	}
	ctx := context.Background()

	last, err := fs.GetVideoSegment(ctx, 0, videoOriginal, length-1)
	if err != nil {
		t.Fatal(err)
	}
	init, err := fs.GetVideoInit(ctx, 0, videoOriginal)
	if err != nil {
		t.Fatal(err)
	}
	first, err := fs.GetVideoSegment(ctx, 0, videoOriginal, 0)
	if err != nil {
		t.Fatal(err)
	}
	again, err := fs.GetVideoSegment(ctx, 0, videoOriginal, 0)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("cached segment = %s want %s", again, first)
	}
	if _, err := fs.GetVideoSegment(ctx, 0, videoOriginal, length); !errors.Is(err, ErrSegmentOutOfRange) {
		t.Fatalf("out of range err = %v", err)
	}
	assertFragment(t, init, first, "h264", 640, 360)
	assertFragment(t, init, last, "h264", 640, 360)

	transcoded, err := fs.GetVideoSegment(ctx, 0, video240p, 0)
	if err != nil {
		t.Fatal(err)
	}
	transcodedInit, err := fs.GetVideoInit(ctx, 0, video240p)
	if err != nil {
		t.Fatal(err)
	}
	assertFragment(t, transcodedInit, transcoded, "h264", 426, 240)
}

func TestGetSegmentRebuildsKilledHead(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}
	if !ffmpegSupportsHLSTimes(t) {
		t.Skip("ffmpeg is missing hls_times")
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "clip.mp4")
	generateSegmentClip(t, source)
	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	if err := getVideoKeyframes(context.Background(), source, 0, kf); err != nil {
		t.Fatal(err)
	}
	fs := &FileStream{
		service: &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()},
		Info: &dto.MediaInfoResult{
			SHA:        "clip",
			SourcePath: source,
			Duration:   probeDuration(t, source),
			Videos: []dto.MediaVideoResult{{
				Index:     0,
				Width:     640,
				Height:    360,
				Keyframes: kf,
			}},
		},
		out:    filepath.Join(dir, "out"),
		videos: cmap.New[VideoKey, *VideoStream](),
	}
	ctx := context.Background()
	stream, err := fs.getVideoStream(ctx, 0, videoOriginal)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process == nil {
			return
		}
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	stream.lock.Lock()
	stream.heads = []Head{{segment: 0, end: 100, command: cmd}}
	stream.lock.Unlock()

	previous := testSegmentWaitStarted
	t.Cleanup(func() { testSegmentWaitStarted = previous })
	entered := make(chan struct{})
	testSegmentWaitStarted = func() {
		stream.lock.Lock()
		stream.killHead(0)
		if stream.heads[0] != DeletedHead {
			t.Errorf("head was not deleted")
		}
		stream.lock.Unlock()
		close(entered)
	}

	type segmentResult struct {
		path string
		err  error
	}
	done := make(chan segmentResult, 1)
	go func() {
		segmentPath, segmentErr := stream.GetSegment(ctx, 0)
		done <- segmentResult{path: segmentPath, err: segmentErr}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("segment wait did not start")
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("killed head is still running")
	}
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		init, err := stream.GetInit(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assertFragment(t, init, got.path, "h264", 640, 360)
	case <-time.After(30 * time.Second):
		t.Fatal("segment was not rebuilt")
	}
}

func ffmpegSupportsHLSTimes(t *testing.T) bool {
	t.Helper()
	output, err := exec.Command("ffmpeg", "-hide_banner", "-h", "muxer=hls").CombinedOutput()
	return err == nil && bytes.Contains(output, []byte("hls_times"))
}

func generateSegmentClip(t *testing.T, path string) {
	t.Helper()
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=4:duration=6.5",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=6.5",
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-g", "8", "-keyint_min", "8", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", "64k",
		path,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, output)
	}
}

func probeDuration(t *testing.T, path string) float64 {
	t.Helper()
	output, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
	if err != nil {
		t.Fatal(err)
	}
	return duration
}

func assertFragment(t *testing.T, initPath, segmentPath, codec string, width, height int) {
	t.Helper()
	init := readSegment(t, initPath)
	segment := readSegment(t, segmentPath)
	if !bytes.Contains(init, []byte("ftyp")) || !bytes.Contains(segment, []byte("moof")) {
		t.Fatalf("init ftyp = %v segment moof = %v", bytes.Contains(init, []byte("ftyp")), bytes.Contains(segment, []byte("moof")))
	}
	joined := filepath.Join(t.TempDir(), "joined.mp4")
	if err := os.WriteFile(joined, append(append([]byte{}, init...), segment...), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(
		"ffprobe", "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=codec_name,width,height",
		"-of", "csv=p=0",
		joined,
	).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	got := strings.TrimSpace(string(output))
	want := codec + "," + strconv.Itoa(width) + "," + strconv.Itoa(height)
	if got != want {
		t.Fatalf("stream = %q want %q", got, want)
	}
}

func readSegment(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) < 8 {
		t.Fatalf("%s is too small: %d", path, len(body))
	}
	return body
}
