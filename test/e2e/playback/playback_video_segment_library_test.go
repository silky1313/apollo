//go:build e2e

package e2e

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPlaybackVideoSegmentLibrary(t *testing.T) {
	baseURL := os.Getenv("E2E_BASE_URL")
	if baseURL == "" {
		t.Skip("set E2E_BASE_URL to the compose video-server")
	}
	library := libraryRoot(t)
	collectionPath := os.Getenv("E2E_COLLECTION_PATH")
	if collectionPath == "" {
		collectionPath = library
	}
	mediaPath := os.Getenv("E2E_MEDIA_PATH")
	if mediaPath == "" {
		mediaPath = "隐入尘烟.mp4"
	}
	if _, err := os.Stat(filepath.Join(library, mediaPath)); err != nil {
		t.Skip(err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}

	client := newClient(t)
	client.Timeout = 5 * time.Minute
	register(t, client, baseURL)
	collection := "片库分片" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, collectionPath)

	playlist := waitForVideoIndexAt(t, client, baseURL, collection, mediaPath, "0", "original", 8*time.Minute)
	query := playbackQuery(collection, mediaPath, videoIndexClientID)
	names, _ := segmentStats(playlist, query)
	if len(names) < 2 {
		t.Fatalf("segments = %v\n%s", names, playlist)
	}
	target := len(names) - 1
	if len(names) > 8 {
		target = 8
	}

	init := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "original", "init.mp4")
	segment := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "original", names[target])
	if _, height := probeJoinedDimension(t, init.Body, segment.Body); height == 0 {
		t.Fatal("original segment has no video")
	}
	start := segmentStart(names, playlist, query, target)
	pts := firstVideoPTS(t, init.Body, segment.Body)
	if math.Abs(pts-start) > 1.5 {
		t.Fatalf("pts = %.3f playlist start = %.3f", pts, start)
	}

	scaled := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "240p", "segment-0.mp4")
	scaledInit := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "240p", "init.mp4")
	_, height := probeJoinedDimension(t, scaledInit.Body, scaled.Body)
	if height != 240 {
		t.Fatalf("240p height = %d", height)
	}
}

func TestPlaybackVideoSegmentLibraryAllOriginal(t *testing.T) {
	if os.Getenv("E2E_ALL_SEGMENTS") != "1" {
		t.Skip("set E2E_ALL_SEGMENTS=1 to fetch every original segment")
	}
	baseURL := os.Getenv("E2E_BASE_URL")
	if baseURL == "" {
		t.Fatal("set E2E_BASE_URL to the compose video-server")
	}
	library := libraryRoot(t)
	mediaPath := os.Getenv("E2E_MEDIA_PATH")
	if mediaPath == "" {
		mediaPath = "隐入尘烟.mp4"
	}
	if _, err := os.Stat(filepath.Join(library, mediaPath)); err != nil {
		t.Fatal(err)
	}

	client := newClient(t)
	client.Timeout = 2 * time.Minute
	register(t, client, baseURL)
	collection := "全部分片" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, library)

	playlist := waitForVideoIndexAt(t, client, baseURL, collection, mediaPath, "0", "original", 8*time.Minute)
	query := playbackQuery(collection, mediaPath, videoIndexClientID)
	names, _ := segmentStats(playlist, query)
	if len(names) < 2 {
		t.Fatalf("segments = %v\n%s", names, playlist)
	}
	init := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "original", "init.mp4")
	if string(init.Body[4:8]) != "ftyp" {
		t.Fatalf("init = %q", init.Body[4:8])
	}
	for i, name := range names {
		segment := getPlaybackSegment(t, client, baseURL, collection, mediaPath, "0", "original", name)
		if len(segment.Body) < 8 || string(segment.Body[4:8]) != "styp" {
			t.Fatalf("%s bytes = %q", name, segment.Body)
		}
		if i == 0 || i == len(names)-1 || (i+1)%100 == 0 {
			t.Logf("%d/%d %s %d bytes", i+1, len(names), name, len(segment.Body))
		}
	}
}

func waitForVideoIndexAt(t *testing.T, client *http.Client, baseURL, collection, mediaPath, video, quality string, limit time.Duration) string {
	t.Helper()
	status, contentType, body := getVideoIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, video, quality)
	if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
		t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
	}
	deadline := time.Now().Add(limit)
	for !strings.HasSuffix(body, "#EXT-X-ENDLIST") {
		if time.Now().After(deadline) {
			t.Fatalf("playlist did not finish\n%s", tail(body, 400))
		}
		time.Sleep(500 * time.Millisecond)
		status, contentType, body = getVideoIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, video, quality)
		if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	}
	return body
}

func segmentStart(names []string, playlist, query string, index int) float64 {
	lines := strings.Split(playlist, "\n")
	var start float64
	seen := 0
	for i, line := range lines {
		if !strings.HasPrefix(line, "#EXTINF:") || i+1 >= len(lines) {
			continue
		}
		if seen == index {
			return start
		}
		value, err := strconv.ParseFloat(strings.TrimPrefix(line, "#EXTINF:"), 64)
		if err != nil {
			return 0
		}
		name := strings.TrimSuffix(lines[i+1], "?"+query)
		if name != names[seen] {
			return 0
		}
		start += value
		seen++
	}
	return start
}

func probeJoinedDimension(t *testing.T, init, segment []byte) (int, int) {
	t.Helper()
	output := probeJoined(t, init, segment, "stream=width,height")
	var width, height int
	if _, err := fmt.Sscanf(strings.TrimSpace(output), "%d,%d", &width, &height); err != nil {
		t.Fatalf("dimension %q: %v", output, err)
	}
	return width, height
}

func firstVideoPTS(t *testing.T, init, segment []byte) float64 {
	t.Helper()
	output := probeJoined(t, init, segment, "packet=pts_time")
	line := strings.TrimSpace(strings.Split(output, "\n")[0])
	pts, err := strconv.ParseFloat(line, 64)
	if err != nil {
		t.Fatalf("pts %q: %v", output, err)
	}
	return pts
}

func probeJoined(t *testing.T, init, segment []byte, entries string) string {
	t.Helper()
	joined := filepath.Join(t.TempDir(), "joined.mp4")
	if err := os.WriteFile(joined, append(append([]byte{}, init...), segment...), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(
		"ffprobe", "-v", "error",
		"-select_streams", "v:0",
		"-show_entries", entries,
		"-of", "csv=p=0",
		joined,
	).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v\n%s", err, output)
	}
	return string(output)
}
