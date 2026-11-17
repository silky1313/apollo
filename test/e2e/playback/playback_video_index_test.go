//go:build e2e

package e2e

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

const videoIndexClientID = "550e8400-e29b-41d4-a716-446655440000"

func libraryRoot(t *testing.T) string {
	t.Helper()
	root := os.Getenv("E2E_LIBRARY_PATH")
	if root == "" {
		t.Skip("set E2E_LIBRARY_PATH to a library mounted into video-server")
	}
	if _, err := os.Stat(root); err != nil {
		t.Skip(err)
	}
	return root
}

type libraryMovie struct {
	name      string
	path      string
	videos    int
	audios    int
	probe     bool
	coverOnly string
}

func TestPlaybackVideoIndexLibrary(t *testing.T) {
	library := libraryRoot(t)
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}

	baseURL := playbackBaseURL(t)
	client := newClient(t)
	client.Timeout = 90 * time.Second
	register(t, client, baseURL)
	collection := "片库" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, library)

	movies := []libraryMovie{
		{name: "chinese h264", path: "隐入尘烟.mp4", videos: 1, audios: 1, probe: true},
		{
			name:   "nested dual audio",
			path:   "星际穿越/Interstellar.2014.IMAX.BluRay.1080p.x264.DTS.2Audio-CnSCG.mkv",
			videos: 1,
			audios: 2,
			probe:  true,
		},
		{
			name:   "spaces and six audio tracks",
			path:   "Fight Club (1999) - 1080p BluRay X265 10bit 6Audio DTS 5.1.mkv",
			videos: 1,
			audios: 6,
		},
		{
			name:      "cover art counted as a video track",
			path:      "沙丘/【酷漫】沙丘.Dune.2021.BD1080P.x265.10bit.AAC.Mandarin&English.CHS-ENG.mp4",
			videos:    2,
			audios:    2,
			coverOnly: "1",
		},
		{
			name:   "punctuation in path",
			path:   "沙丘/【酷漫&亿万】沙丘2.Dune.Part.Two.2024.BD1080P.x265.10bit.AAC.Mandarin&English.CHS-ENG.mp4",
			videos: 2,
			audios: 2,
		},
		{
			name:      "attached pictures beside the movie",
			path:      "你的名字/Kimi.No.Na.Wa.2016.1080p.1080p.BluRay.x264.DTS-HD.MA.5.1-HDC.mkv",
			videos:    5,
			audios:    1,
			coverOnly: "1",
		},
		{
			name:   "4k directory with spaces",
			path:   "3042261-豆瓣8.5-西线无战事 Im Westen nichts Neues/All.Quiet.on.the.Western.Front.2022.2160p.HDR.Netflix.WEBRip.DD.Atmos.5.1.H265-TrollUHD.mkv",
			videos: 1,
			audios: 1,
		},
	}

	var primary string
	for _, movie := range movies {
		t.Run(movie.name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(library, movie.path)); err != nil {
				t.Fatal(err)
			}
			first, final := waitForVideoIndex(t, client, baseURL, collection, movie.path, "0", "original")
			duration, videos, audios := mediaShape(t, client, baseURL, collection, movie.path)
			if videos != movie.videos || audios != movie.audios {
				t.Fatalf("videos = %d audios = %d", videos, audios)
			}
			query := playbackQuery(collection, movie.path, videoIndexClientID)
			segments := assertCompletedIndex(t, final, query, duration)
			if !strings.HasSuffix(first, "#EXT-X-ENDLIST") {
				partial := countSegments(first)
				if partial >= segments || strings.Contains(first, "#EXT-X-ENDLIST") {
					t.Fatalf("partial segments = %d final = %d\n%s", partial, segments, first)
				}
			}
			if movie.probe {
				times := probeKeyframeTimes(t, filepath.Join(library, movie.path), 0)
				want := completedPlaylist(times, duration, query)
				if final != want {
					t.Fatalf("playlist segments = %d probe keyframes = %d", segments, len(times))
				}
				stored := waitStoredKeyframes(t, collection, movie.path, 0)
				if len(stored) != len(times) {
					t.Fatalf("stored = %d probe = %d", len(stored), len(times))
				}
				if version := keyframeVersion(t, collection, movie.path); version != 1 {
					t.Fatalf("ver_keyframes = %d", version)
				}
			}
			if primary == "" {
				primary = movie.path
				for _, quality := range []string{"720p", "240p", "transcode"} {
					_, body := waitForVideoIndex(t, client, baseURL, collection, movie.path, "0", quality)
					if body != final {
						t.Fatalf("%s playlist differs", quality)
					}
				}
			}
			if movie.coverOnly != "" {
				status, contentType, body := getVideoIndex(t, client, baseURL, collection, movie.path, videoIndexClientID, movie.coverOnly, "original")
				if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
					t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
				}
				if strings.Contains(body, "segment-") || strings.Contains(body, "#EXT-X-ENDLIST") || !strings.Contains(body, "#EXTM3U") {
					t.Fatalf("cover playlist =\n%s", body)
				}
			}
		})
	}

	t.Run("invalid client", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection, movies[0].path, "", "0", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "playback.invalid_client_id")
	})

	t.Run("invalid quality", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "0", "nope")
		expectIndexError(t, status, body, http.StatusBadRequest, "playback.invalid_quality")
	})

	t.Run("invalid track", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "x", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "common.invalid_params")
		status, _, body = getVideoIndex(t, client, baseURL, collection, movies[0].path, videoIndexClientID, "4", "original")
		expectIndexError(t, status, body, http.StatusBadRequest, "common.invalid_params")
	})

	t.Run("missing file", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection, "missing.mp4", videoIndexClientID, "0", "original")
		if status == http.StatusOK || strings.Contains(body, "#EXTM3U") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})

	t.Run("unknown collection", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection+"-missing", movies[0].path, videoIndexClientID, "0", "original")
		expectIndexError(t, status, body, http.StatusNotFound, "video_collection.not_found")
	})

	t.Run("unauthenticated", func(t *testing.T) {
		status, _, body := getVideoIndex(t, newClient(t), baseURL, collection, movies[0].path, videoIndexClientID, "0", "original")
		expectIndexError(t, status, body, http.StatusUnauthorized, "auth.unauthorized")
	})

	t.Run("path escapes collection", func(t *testing.T) {
		status, _, body := getVideoIndex(t, client, baseURL, collection, "../outside.mp4", videoIndexClientID, "0", "original")
		if status == http.StatusOK || strings.Contains(body, "#EXTM3U") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})
}

func waitForVideoIndex(t *testing.T, client *http.Client, baseURL, collection, mediaPath, video, quality string) (string, string) {
	t.Helper()
	status, contentType, body := getVideoIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, video, quality)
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
		status, contentType, body = getVideoIndex(t, client, baseURL, collection, mediaPath, videoIndexClientID, video, quality)
		if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	}
	return first, body
}

func assertCompletedIndex(t *testing.T, body, query string, duration float64) int {
	t.Helper()
	for _, part := range []string{
		"#EXTM3U\n",
		"#EXT-X-VERSION:7\n",
		"#EXT-X-PLAYLIST-TYPE:EVENT\n",
		"#EXT-X-TARGETDURATION:4\n",
		"#EXT-X-MEDIA-SEQUENCE:0\n",
		"#EXT-X-INDEPENDENT-SEGMENTS\n",
		`#EXT-X-MAP:URI="init.mp4?` + query + `"`,
	} {
		if !strings.Contains(body, part) {
			t.Fatalf("playlist missing %q\n%s", part, tail(body, 500))
		}
	}
	if strings.Count(body, "#EXT-X-ENDLIST") != 1 || !strings.HasSuffix(body, "#EXT-X-ENDLIST") {
		t.Fatalf("playlist ending = %q", tail(body, 200))
	}
	names, sum := segmentStats(body, query)
	for i, name := range names {
		if name != fmt.Sprintf("segment-%d.mp4", i) {
			t.Fatalf("segment %d = %s", i, name)
		}
	}
	if len(names) == 0 || math.Abs(sum-duration) > 0.05 {
		t.Fatalf("segments = %d sum = %.6f duration = %.6f", len(names), sum, duration)
	}
	return len(names)
}

func segmentStats(body, query string) ([]string, float64) {
	var names []string
	var sum float64
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "#EXTINF:") {
			continue
		}
		value, err := strconv.ParseFloat(strings.TrimPrefix(line, "#EXTINF:"), 64)
		if err != nil || i+1 >= len(lines) {
			return nil, 0
		}
		sum += value
		names = append(names, strings.TrimSuffix(lines[i+1], "?"+query))
	}
	return names, sum
}

func countSegments(body string) int {
	count := 0
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "segment-") {
			count++
		}
	}
	return count
}

func mediaShape(t *testing.T, client *http.Client, baseURL, collection, mediaPath string) (float64, int, int) {
	t.Helper()
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	resp, err := client.Get(baseURL + "/api/videos/playback/info?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("info status = %d body = %s", resp.StatusCode, raw)
	}
	var info struct {
		Duration float64           `json:"duration"`
		Videos   []json.RawMessage `json:"videos"`
		Audios   []json.RawMessage `json:"audios"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	return info.Duration, len(info.Videos), len(info.Audios)
}

func tail(body string, n int) string {
	if len(body) <= n {
		return body
	}
	return body[len(body)-n:]
}

func getVideoIndex(t *testing.T, client *http.Client, baseURL, collection, mediaPath, clientID, video, quality string) (int, string, string) {
	t.Helper()
	status, contentType, body, err := fetchVideoIndex(client, baseURL, collection, mediaPath, clientID, video, quality)
	if err != nil {
		t.Fatal(err)
	}
	return status, contentType, body
}

func fetchVideoIndex(client *http.Client, baseURL, collection, mediaPath, clientID, video, quality string) (int, string, string, error) {
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	if clientID != "" {
		query.Set("clientId", clientID)
	}
	target := fmt.Sprintf("%s/api/videos/playback/%s/%s/index.m3u8?%s", baseURL, url.PathEscape(video), url.PathEscape(quality), query.Encode())
	resp, err := client.Get(target)
	if err != nil {
		return 0, "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, "", "", err
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(body), nil
}

func playbackQuery(collection, mediaPath, clientID string) string {
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	query.Set("clientId", clientID)
	return query.Encode()
}

func completedPlaylist(times []float64, duration float64, query string) string {
	var index strings.Builder
	fmt.Fprintf(&index, `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:4
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4?%s"
`, query)
	for segment := 0; segment < len(times)-1; segment++ {
		fmt.Fprintf(&index, "#EXTINF:%.6f\n", times[segment+1]-times[segment])
		fmt.Fprintf(&index, "segment-%d.mp4?%s\n", segment, query)
	}
	if len(times) > 0 {
		fmt.Fprintf(&index, "#EXTINF:%.6f\n", duration-times[len(times)-1])
		fmt.Fprintf(&index, "segment-%d.mp4?%s\n", len(times)-1, query)
		index.WriteString("#EXT-X-ENDLIST")
	}
	return index.String()
}

func probeKeyframeTimes(t *testing.T, path string, index int) []float64 {
	t.Helper()
	cmd := exec.Command("ffprobe",
		"-loglevel", "error",
		"-select_streams", fmt.Sprintf("V:%d", index),
		"-show_entries", "packet=pts_time,flags",
		"-fflags", "+genpts",
		"-of", "csv=print_section=0",
		path,
	)
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	var times []float64
	for _, frame := range strings.Split(string(output), "\n") {
		if frame == "" {
			continue
		}
		parts := strings.Split(frame, ",")
		pts, flags := parts[0], parts[1]
		if pts == "N/A" {
			break
		}
		if flags[0] != 'K' {
			continue
		}
		value, err := strconv.ParseFloat(pts, 64)
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, value)
	}
	if len(times) == 0 {
		t.Fatalf("no keyframes in %s track %d", path, index)
	}
	return times
}

func waitStoredKeyframes(t *testing.T, collection, relPath string, index int) []float64 {
	t.Helper()
	db := openE2EDB(t)
	defer db.Close()
	deadline := time.Now().Add(8 * time.Second)
	for {
		var raw []byte
		err := db.QueryRow(`
			SELECT v.keyframes
			FROM media_videos v
			JOIN media_info i ON i.id = v.media_info_id
			JOIN video_collections c ON c.id = i.video_collection_id
			WHERE i.path = ? AND v.idx = ? AND v.keyframes IS NOT NULL
			ORDER BY c.name = ? DESC
			LIMIT 1`,
			relPath, index, collection,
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

func keyframeVersion(t *testing.T, collection, relPath string) int {
	t.Helper()
	db := openE2EDB(t)
	defer db.Close()
	var version int
	err := db.QueryRow(`
		SELECT i.ver_keyframes
		FROM media_info i
		JOIN video_collections c ON c.id = i.video_collection_id
		WHERE i.path = ? AND i.ver_keyframes > 0
		ORDER BY c.name = ? DESC
		LIMIT 1`,
		relPath, collection,
	).Scan(&version)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func openE2EDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("mysql", mysqlDSN(t))
	if err != nil {
		t.Fatal("open mysql")
	}
	return db
}

func expectIndexError(t *testing.T, status int, body string, wantStatus int, code string) {
	t.Helper()
	if status != wantStatus || !strings.Contains(body, code) || strings.Contains(body, "#EXTM3U") {
		t.Fatalf("status = %d body = %s", status, body)
	}
}
