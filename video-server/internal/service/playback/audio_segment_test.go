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

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
)

func TestAudioSegmentFiles(t *testing.T) {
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
	duration := probeDuration(t, source)
	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	info := &dto.MediaInfoResult{
		SHA:        "clip",
		SourcePath: source,
		Duration:   duration,
		Audios: []dto.MediaAudioResult{{
			Index:     0,
			Channels:  1,
			Codec:     "aac",
			Bitrate:   64_000,
			Keyframes: kf,
		}},
	}
	if err := getAudioKeyframes(context.Background(), info, 0, kf); err != nil {
		t.Fatal(err)
	}
	length, isDone := kf.Length()
	if !isDone || length < 2 {
		t.Fatalf("keyframes = %d done = %v", length, isDone)
	}

	fs := &FileStream{
		service: &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()},
		Info:    info,
		out:     filepath.Join(dir, "out"),
		audios:  cmap.New[AudioKey, *AudioStream](),
	}
	ctx := context.Background()

	last, err := fs.GetAudioSegment(ctx, 0, audioOriginal, length-1)
	if err != nil {
		t.Fatal(err)
	}
	init, err := fs.GetAudioInit(ctx, 0, audioOriginal)
	if err != nil {
		t.Fatal(err)
	}
	first, err := fs.GetAudioSegment(ctx, 0, audioOriginal, 0)
	if err != nil {
		t.Fatal(err)
	}
	again, err := fs.GetAudioSegment(ctx, 0, audioOriginal, 0)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("cached segment = %s want %s", again, first)
	}
	if _, err := fs.GetAudioSegment(ctx, 0, audioOriginal, length); !errors.Is(err, ErrSegmentOutOfRange) {
		t.Fatalf("out of range err = %v", err)
	}
	assertAudioFragment(t, init, first, "aac", 1)
	assertAudioFragment(t, init, last, "aac", 1)

	transcoded, err := fs.GetAudioSegment(ctx, 0, audio128k, 0)
	if err != nil {
		t.Fatal(err)
	}
	transcodedInit, err := fs.GetAudioInit(ctx, 0, audio128k)
	if err != nil {
		t.Fatal(err)
	}
	assertAudioFragment(t, transcodedInit, transcoded, "aac", 2)
}

func assertAudioFragment(t *testing.T, initPath, segmentPath, codec string, channels int) {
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
		"-select_streams", "a:0",
		"-show_entries", "stream=codec_name,channels",
		"-of", "csv=p=0",
		joined,
	).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v\n%s", err, output)
	}
	got := strings.TrimSpace(string(output))
	want := codec + "," + strconv.Itoa(channels)
	if got != want {
		t.Fatalf("stream = %q want %q", got, want)
	}
}
