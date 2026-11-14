//go:build e2e

package e2e

import (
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

const masterClientID = "550e8400-e29b-41d4-a716-446655440000"

func TestPlaybackMaster(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}

	mediaDir := t.TempDir()
	clipDir := filepath.Join(mediaDir, "clips")
	if err := os.Mkdir(clipDir, 0o755); err != nil {
		t.Fatal(err)
	}
	generateMasterFixtures(t, clipDir)

	baseURL := startServerOn(t, t.TempDir(), 18082)
	client := newClient(t)
	client.Timeout = 30 * time.Second
	register(t, client, baseURL)
	collection := "电影" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, mediaDir)

	t.Run("h264 high omits same resolution transcode", func(t *testing.T) {
		status, contentType, body := getMaster(t, client, baseURL, collection, "clips/high.mp4", masterClientID)
		if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
		requirePlaylist(t, body,
			"#EXTM3U",
			"#EXT-X-VERSION:7",
			"0/original/index.m3u8?",
			"0/720p/index.m3u8?",
			"0/480p/index.m3u8?",
			"0/360p/index.m3u8?",
			"0/240p/index.m3u8?",
			"avc1.6400",
			`AUDIO="a-original"`,
			`AUDIO="a-128k"`,
			"audio/0/original/index.m3u8?",
			"CLOSED-CAPTIONS=NONE",
			"clientId="+masterClientID,
			"path=clips%2Fhigh.mp4",
		)
		rejectPlaylist(t, body, "/transcode/", "0/1080p/index.m3u8", "0/1440p/index.m3u8", "0/4k/index.m3u8")
		againStatus, _, again := getMaster(t, client, baseURL, collection, "clips/high.mp4", masterClientID)
		if againStatus != http.StatusOK || again != body {
			t.Fatalf("repeat status = %d same = %v", againStatus, again == body)
		}
	})

	t.Run("baseline advertises transcode and alternate audio", func(t *testing.T) {
		_, _, body := getMasterOK(t, client, baseURL, collection, "clips/baseline.mkv")
		requirePlaylist(t, body,
			"0/transcode/index.m3u8?",
			"0/360p/index.m3u8?",
			"0/240p/index.m3u8?",
			"avc1.4240",
			"avc1.640028",
			"mp4a.40.34",
			"mp4a.40.2",
			`AUDIO="a-original"`,
			`AUDIO="a-128k"`,
		)
		if countVariants(body, "0/original/index.m3u8?") != 2 || countVariants(body, "0/transcode/index.m3u8?") != 2 {
			t.Fatalf("expected two audio groups for original and transcode\n%s", body)
		}
		rejectPlaylist(t, body, "0/480p/index.m3u8", "0/720p/index.m3u8")
	})

	t.Run("hevc advertises same resolution transcode", func(t *testing.T) {
		_, _, body := getMasterOK(t, client, baseURL, collection, "clips/hevc.mp4")
		requirePlaylist(t, body, "hvc1", "0/transcode/index.m3u8?", "avc1.640028", "0/480p/index.m3u8?", "0/240p/index.m3u8?")
		if countVariants(body, "0/original/index.m3u8?") != 1 || countVariants(body, "0/transcode/index.m3u8?") != 1 {
			t.Fatalf("aac source should keep one audio group on original and transcode\n%s", body)
		}
		rejectPlaylist(t, body, "0/720p/index.m3u8")
	})

	t.Run("multiple audio tracks", func(t *testing.T) {
		_, _, body := getMasterOK(t, client, baseURL, collection, "clips/multi-audio.mp4")
		requirePlaylist(t, body, "0/240p/index.m3u8?", "audio/0/original/index.m3u8?", "audio/1/original/index.m3u8?")
		rejectPlaylist(t, body, "0/360p/index.m3u8", "0/480p/index.m3u8", "/transcode/")
		for _, line := range strings.Split(body, "\n") {
			if !strings.Contains(line, "#EXT-X-MEDIA:TYPE=AUDIO") {
				continue
			}
			defaultTrack := strings.Contains(line, `URI="audio/0/`)
			if defaultTrack != strings.Contains(line, "DEFAULT=YES") {
				t.Fatalf("default flag = %v line = %s", defaultTrack, line)
			}
		}
	})

	t.Run("silent video has no audio rendition", func(t *testing.T) {
		_, _, body := getMasterOK(t, client, baseURL, collection, "clips/silent.mp4")
		requirePlaylist(t, body, "0/original/index.m3u8?", "avc1.6400", "CLOSED-CAPTIONS=NONE")
		rejectPlaylist(t, body, "TYPE=AUDIO", "AUDIO=", "/transcode/", "0/240p/index.m3u8")
	})

	t.Run("multiple video tracks", func(t *testing.T) {
		_, _, body := getMasterOK(t, client, baseURL, collection, "clips/multi-video.mkv")
		requirePlaylist(t, body,
			"#EXT-X-MEDIA:TYPE=VIDEO,",
			"DEFAULT=YES",
			`URI="1/original/index.m3u8?`,
			"\n0/original/index.m3u8?",
		)
		rejectPlaylist(t, body, "\n1/original/index.m3u8", "/transcode/", "0/240p/index.m3u8")
	})

	t.Run("invalid client", func(t *testing.T) {
		status, _, body := getMaster(t, client, baseURL, collection, "clips/high.mp4", "")
		if status != http.StatusBadRequest || !strings.Contains(body, "playback.invalid_client_id") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		status, _, body := getMaster(t, client, baseURL, collection, "clips/missing.mp4", masterClientID)
		if status == http.StatusOK || strings.Contains(body, "#EXTM3U") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})
}

func generateMasterFixtures(t *testing.T, clipDir string) {
	t.Helper()
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=8:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx264", "-profile:v", "high", "-level:v", "4.0", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-c:a", "aac", "-b:a", "160k",
		"-shortest", filepath.Join(clipDir, "high.mp4"),
	)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=854x480:rate=8:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx264", "-profile:v", "baseline", "-level:v", "3.0", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-c:a", "libmp3lame", "-b:a", "128k",
		"-shortest", filepath.Join(clipDir, "baseline.mkv"),
	)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=8:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-tag:v", "hvc1",
		"-c:a", "aac", "-b:a", "128k",
		"-shortest", filepath.Join(clipDir, "hevc.mp4"),
	)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=8:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=1",
		"-map", "0:v:0", "-map", "1:a:0", "-map", "2:a:0",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-c:a", "aac", "-b:a", "96k",
		"-metadata:s:a:0", "language=eng",
		"-metadata:s:a:1", "language=jpn",
		"-disposition:a:0", "default",
		"-disposition:a:1", "0",
		"-shortest", filepath.Join(clipDir, "multi-audio.mp4"),
	)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=8:duration=1",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-an", filepath.Join(clipDir, "silent.mp4"),
	)
	ffmpeg(t,
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=8:duration=1",
		"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=8:duration=1",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1",
		"-map", "0:v:0", "-map", "1:v:0", "-map", "2:a:0",
		"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-c:a", "aac", "-b:a", "96k",
		"-disposition:v:0", "default",
		"-disposition:v:1", "0",
		"-shortest", filepath.Join(clipDir, "multi-video.mkv"),
	)
}

func ffmpeg(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg %s: %v\n%s", strings.Join(args, " "), err, output)
	}
}

func getMasterOK(t *testing.T, client *http.Client, baseURL, collection, mediaPath string) (int, string, string) {
	t.Helper()
	status, contentType, body := getMaster(t, client, baseURL, collection, mediaPath, masterClientID)
	if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
		t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
	}
	if !strings.Contains(body, url.QueryEscape(collection)) {
		t.Fatalf("playlist query missing collection encoding\n%s", body)
	}
	return status, contentType, body
}

func getMaster(t *testing.T, client *http.Client, baseURL, collection, mediaPath, clientID string) (int, string, string) {
	t.Helper()
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	if clientID != "" {
		query.Set("clientId", clientID)
	}
	target := baseURL + "/api/videos/playback/master.m3u8?" + query.Encode()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
}

func countVariants(body, prefix string) int {
	count := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix) {
			count++
		}
	}
	return count
}

func requirePlaylist(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(body, part) {
			t.Fatalf("playlist missing %q\n%s", part, body)
		}
	}
}

func rejectPlaylist(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(body, part) {
			t.Fatalf("playlist unexpectedly contains %q\n%s", part, body)
		}
	}
}
