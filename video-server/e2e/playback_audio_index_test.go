//go:build e2e

package e2e

import (
	"encoding/json"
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

func TestPlaybackAudioIndexLibrary(t *testing.T) {
	if _, err := os.Stat(movieLibrary); err != nil {
		t.Skip("movie library is not mounted")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}

	baseURL := startServerOn(t, t.TempDir(), 18087)
	client := newClient(t)
	client.Timeout = 90 * time.Second
	register(t, client, baseURL)
	collection := "音轨" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, movieLibrary)

	movies := []struct {
		name  string
		path  string
		audio string
	}{
		{name: "chinese h264", path: "隐入尘烟.mp4", audio: "0"},
		{
			name:  "interstellar audio 0",
			path:  "星际穿越/Interstellar.2014.IMAX.BluRay.1080p.x264.DTS.2Audio-CnSCG.mkv",
			audio: "0",
		},
		{
			name:  "interstellar audio 1",
			path:  "星际穿越/Interstellar.2014.IMAX.BluRay.1080p.x264.DTS.2Audio-CnSCG.mkv",
			audio: "1",
		},
		{
			name:  "fight club audio 5",
			path:  "Fight Club (1999) - 1080p BluRay X265 10bit 6Audio DTS 5.1.mkv",
			audio: "5",
		},
	}

	var primary string
	for _, movie := range movies {
		t.Run(movie.name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(movieLibrary, movie.path)); err != nil {
				t.Fatal(err)
			}
			first, final := waitForAudioIndex(t, client, baseURL, collection, movie.path, movie.audio, "original")
			duration, _, audios := mediaShape(t, client, baseURL, collection, movie.path)
			audioIndex, err := strconv.Atoi(movie.audio)
			if err != nil {
				t.Fatal(err)
			}
			if audioIndex >= audios {
				t.Fatalf("audio %d of %d", audioIndex, audios)
			}
			query := playbackQuery(collection, movie.path, videoIndexClientID)
			segments := assertCompletedIndex(t, final, query, duration)
			if !strings.HasSuffix(first, "#EXT-X-ENDLIST") {
				partial := countSegments(first)
				if partial >= segments || strings.Contains(first, "#EXT-X-ENDLIST") {
					t.Fatalf("partial segments = %d final = %d\n%s", partial, segments, first)
				}
			}
			times := probeAudioPacketTimes(t, filepath.Join(movieLibrary, movie.path), audioIndex, duration)
			want := completedPlaylist(times, duration, query)
			if final != want {
				t.Fatalf("playlist segments = %d probe packets = %d", segments, len(times))
			}
			stored := waitStoredAudioKeyframes(t, collection, movie.path, audioIndex)
			if len(stored) != len(times) {
				t.Fatalf("stored = %d probe = %d", len(stored), len(times))
			}
			if version := keyframeVersion(t, collection, movie.path); version != 1 {
				t.Fatalf("ver_keyframes = %d", version)
			}
			if primary == "" {
				primary = movie.path
				for _, quality := range []string{"128k", "512k"} {
					_, body := waitForAudioIndex(t, client, baseURL, collection, movie.path, movie.audio, quality)
					if body != final {
						t.Fatalf("%s playlist differs", quality)
					}
				}
			}
		})
	}

	t.Run("invalid client", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection, movies[0].path, "", "0", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "playback.invalid_client_id")
	})

	t.Run("invalid quality", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "0", "nope")
		expectIndexError(t, status, body, http.StatusBadRequest, "playback.invalid_quality")
	})

	t.Run("invalid track", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "x", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "common.invalid_params")
		status, _, body = getAudioIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "4", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "common.invalid_params")
	})

	t.Run("missing file", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection, "missing.mp4", videoIndexClientID, "0", "original")
		if status == http.StatusOK || strings.Contains(body, "#EXTM3U") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})

	t.Run("unknown collection", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection+"-missing", movies[0].path, videoIndexClientID, "0", "original")
		expectIndexError(t, status, body, http.StatusNotFound, "video_collection.not_found")
	})

	t.Run("unauthenticated", func(t *testing.T) {
		status, _, body := getAudioIndex(t, newClient(t), baseURL, collection, movies[0].path, videoIndexClientID, "0", "original")
		expectIndexError(t, status, body, http.StatusUnauthorized, "auth.unauthorized")
	})

	t.Run("path escapes collection", func(t *testing.T) {
		status, _, body := getAudioIndex(t, client, baseURL, collection, "../outside.mp4", videoIndexClientID, "0", "original")
		if status == http.StatusOK || strings.Contains(body, "#EXTM3U") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})
}

func waitForAudioIndex(t *testing.T, client *http.Client, baseURL, collection, mediaPath, audio, quality string) (string, string) {
	t.Helper()
	status, contentType, body := getAudioIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, audio, quality)
	if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") || !strings.Contains(body, "#EXTM3U") {
		t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
	}
	first := body
	deadline := time.Now().Add(3 * time.Minute)
	for !strings.HasSuffix(body, "#EXT-X-ENDLIST") {
		if time.Now().After(deadline) {
			t.Fatalf("playlist did not finish\n%s", tail(body, 400))
		}
		time.Sleep(300 * time.Millisecond)
		status, contentType, body = getAudioIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, audio, quality)
		if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	}
	return first, body
}

func getAudioIndex(t *testing.T, client *http.Client, baseURL, collection, mediaPath, clientID, audio, quality string) (int, string, string) {
	t.Helper()
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	if clientID != "" {
		query.Set("clientId", clientID)
	}
	target := fmt.Sprintf("%s/api/videos/playback/audio/%s/%s/index.m3u8?%s", baseURL, url.PathEscape(audio), url.PathEscape(quality), query.Encode())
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

func probeAudioPacketTimes(t *testing.T, path string, index int, duration float64) []float64 {
	t.Helper()
	count := int(duration/4) + 1
	intervals := make([]string, count)
	for i := range intervals {
		intervals[i] = fmt.Sprintf("%d%%+#1", i*4)
	}
	cmd := exec.Command("ffprobe",
		"-loglevel", "error",
		"-select_streams", fmt.Sprintf("a:%d", index),
		"-show_entries", "packet=pts_time",
		"-fflags", "+genpts",
		"-read_intervals", strings.Join(intervals, ","),
		"-of", "csv=print_section=0",
		path,
	)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	var times []float64
	for _, line := range strings.Split(string(output), "\n") {
		pts := strings.TrimSuffix(line, ",")
		if pts == "" || pts == "N/A" {
			continue
		}
		value, err := strconv.ParseFloat(pts, 64)
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, value)
	}
	if len(times) == 0 {
		t.Fatalf("no audio packets in %s track %d", path, index)
	}
	return times
}

func waitStoredAudioKeyframes(t *testing.T, collection, relPath string, index int) []float64 {
	t.Helper()
	db := openE2EDB(t)
	defer db.Close()
	deadline := time.Now().Add(8 * time.Second)
	for {
		var raw []byte
		err := db.QueryRow(`
			SELECT a.keyframes
			FROM media_audios a
			JOIN media_info i ON i.id = a.media_info_id
			JOIN video_collections c ON c.id = i.video_collection_id
			WHERE c.name = ? AND i.path = ? AND a.idx = ?`,
			collection, relPath, index,
		).Scan(&raw)
		if err == nil && len(raw) > 0 && string(raw) != "null" {
			var times []float64
			if err := json.Unmarshal(raw, &times); err != nil {
				t.Fatalf("stored keyframes: %v", err)
			}
			return times
		}
		if time.Now().After(deadline) {
			t.Fatalf("keyframes were not stored: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
