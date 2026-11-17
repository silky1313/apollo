//go:build e2e

package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPlaybackAudioSegment(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}
	mediaDir := playbackScratch(t)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=4:duration=6.5",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=6.5",
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-g", "8", "-keyint_min", "8", "-sc_threshold", "0",
		"-c:a", "aac", "-b:a", "64k", "-ac", "1",
		filepath.Join(mediaDir, "clip.mp4"),
	)

	baseURL := playbackBaseURL(t)
	client := newClient(t)
	client.Timeout = 2 * time.Minute
	register(t, client, baseURL)
	collection := "音轨分片" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, mediaDir)

	_, playlist := waitForAudioIndex(t, client, baseURL, collection, "clip.mp4", "0", "original")
	names, _ := segmentStats(playlist, playbackQuery(collection, "clip.mp4", videoIndexClientID))
	if len(names) < 2 {
		t.Fatalf("segments = %v\n%s", names, playlist)
	}

	last := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "original", names[len(names)-1])
	init := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "original", "init.mp4")
	first := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "original", names[0])
	again := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "original", names[0])
	if !bytes.Equal(first.Body, again.Body) {
		t.Fatalf("repeat segment changed: %d vs %d", len(first.Body), len(again.Body))
	}
	assertPlaybackAudioFragment(t, init.Body, first.Body, "aac", 1)
	assertPlaybackAudioFragment(t, init.Body, last.Body, "aac", 1)
	if got := string(init.Body[4:8]); got != "ftyp" {
		t.Fatalf("ftyp = %q", got)
	}
	if got := string(first.Body[4:8]); got != "styp" {
		t.Fatalf("styp = %q", got)
	}

	partial := getPlaybackAudioSegmentRange(t, client, baseURL, collection, "clip.mp4", "0", "original", "init.mp4", "bytes=4-7")
	if partial.Status != http.StatusPartialContent || string(partial.Body) != "ftyp" {
		t.Fatalf("status = %d body = %q", partial.Status, partial.Body)
	}
	if got := partial.Header.Get("Content-Range"); !strings.HasPrefix(got, "bytes 4-7/") {
		t.Fatalf("content range = %q", got)
	}

	transcoded := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "128k", "segment-0.mp4")
	transcodedInit := getPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "0", "128k", "init.mp4")
	assertPlaybackAudioFragment(t, transcodedInit.Body, transcoded.Body, "aac", 2)

	t.Run("out of range", func(t *testing.T) {
		status, _, body := fetchPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", videoIndexClientID, "0", "original", "segment-9999.mp4")
		expectIndexError(t, status, string(body), http.StatusNotFound, "playback.segment_not_found")
	})

	t.Run("invalid chunk", func(t *testing.T) {
		status, _, body := fetchPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", videoIndexClientID, "0", "original", "segment-01.mp4")
		expectIndexError(t, status, string(body), http.StatusBadRequest, "common.invalid_params")
	})

	t.Run("invalid client", func(t *testing.T) {
		status, _, body := fetchPlaybackAudioSegment(t, client, baseURL, collection, "clip.mp4", "", "0", "original", "segment-0.mp4")
		expectIndexError(t, status, string(body), http.StatusBadRequest, "playback.invalid_client_id")
	})
}

func getPlaybackAudioSegment(t *testing.T, client *http.Client, baseURL, collection, mediaPath, audio, quality, chunk string) playbackSegmentResponse {
	t.Helper()
	status, header, body := fetchPlaybackAudioSegment(t, client, baseURL, collection, mediaPath, videoIndexClientID, audio, quality, chunk)
	if status != http.StatusOK || !strings.Contains(header.Get("Content-Type"), "video/mp4") || header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("status = %d content-type = %q accept-ranges = %q body = %s", status, header.Get("Content-Type"), header.Get("Accept-Ranges"), body)
	}
	if got := header.Get("Content-Length"); got != strconv.Itoa(len(body)) {
		t.Fatalf("content length = %q size = %d", got, len(body))
	}
	return playbackSegmentResponse{Status: status, Header: header, Body: body}
}

func getPlaybackAudioSegmentRange(t *testing.T, client *http.Client, baseURL, collection, mediaPath, audio, quality, chunk, rang string) playbackSegmentResponse {
	t.Helper()
	target := playbackAudioSegmentURL(baseURL, collection, mediaPath, videoIndexClientID, audio, quality, chunk)
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", rang)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return playbackSegmentResponse{Status: resp.StatusCode, Header: resp.Header, Body: body}
}

func fetchPlaybackAudioSegment(t *testing.T, client *http.Client, baseURL, collection, mediaPath, clientID, audio, quality, chunk string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := client.Get(playbackAudioSegmentURL(baseURL, collection, mediaPath, clientID, audio, quality, chunk))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Clone(), body
}

func playbackAudioSegmentURL(baseURL, collection, mediaPath, clientID, audio, quality, chunk string) string {
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	if clientID != "" {
		query.Set("clientId", clientID)
	}
	return fmt.Sprintf("%s/api/videos/playback/audio/%s/%s/%s?%s", baseURL, url.PathEscape(audio), url.PathEscape(quality), url.PathEscape(chunk), query.Encode())
}

func assertPlaybackAudioFragment(t *testing.T, init, segment []byte, codec string, channels int) {
	t.Helper()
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
	want := fmt.Sprintf("%s,%d", codec, channels)
	if got != want {
		t.Fatalf("stream = %q want %q", got, want)
	}
}
