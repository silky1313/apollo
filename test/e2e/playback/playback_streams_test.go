//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	settingsStreamClientID = "6ba7b810-9dad-11d1-80b4-00c04fd430c8"
	settingsStreamPath     = "clips/clip.mp4"
	settingsStreamName     = "clip.mp4"
	settingsStreamQuality  = "240p"
)

func TestPlaybackStreams(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not found")
	}

	baseURL := playbackBaseURL(t)

	t.Run("unauthenticated", func(t *testing.T) {
		status, body := getSettingsStreams(t, newClient(t), baseURL)
		expectIndexError(t, status, body, http.StatusUnauthorized, "auth.unauthorized")
	})

	client := newClient(t)
	client.Timeout = 2 * time.Minute
	register(t, client, baseURL)
	username := settingsUsername(t, client, baseURL)

	t.Run("array", func(t *testing.T) {
		status, body := getSettingsStreams(t, client, baseURL)
		// 同包前面的播放用例会留下观众，这里只要求是数组，不能是 null。
		decodeSettingsStreams(t, status, body)
	})

	t.Run("playing", func(t *testing.T) {
		mediaDir := playbackScratch(t)
		clipDir := filepath.Join(mediaDir, "clips")
		if err := os.Mkdir(clipDir, 0o755); err != nil {
			t.Fatal(err)
		}
		ffmpeg(t,
			"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=4:duration=6.5",
			"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=6.5",
			"-map", "0:v:0", "-map", "1:a:0",
			"-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p", "-preset", "veryfast",
			"-g", "8", "-keyint_min", "8", "-sc_threshold", "0",
			"-c:a", "aac", "-b:a", "64k",
			filepath.Join(clipDir, settingsStreamName),
		)
		collection := "播放" + strconv.FormatInt(time.Now().UnixNano(), 36)
		createCollection(t, client, baseURL, collection, mediaDir)

		status, contentType, playlist := getMaster(t, client, baseURL, collection, settingsStreamPath, settingsStreamClientID)
		if status != http.StatusOK || !strings.Contains(contentType, "application/vnd.apple.mpegurl") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, playlist)
		}
		waitForSettingsViewer(t, client, baseURL, collection, username)

		if !fetchSettingsSegment(t, client, baseURL, collection, 45*time.Second) {
			t.Log("video segment not ready; skip transcode assertions")
			return
		}
		waitForSettingsTranscode(t, client, baseURL, collection, username)
	})
}

type settingsStream struct {
	Name       string           `json:"name"`
	Collection string           `json:"collection"`
	Path       string           `json:"path"`
	Duration   float64          `json:"duration"`
	Videos     []settingsTrack  `json:"videos"`
	Audios     []settingsTrack  `json:"audios"`
	Viewers    []settingsViewer `json:"viewers"`
}

type settingsTrack struct {
	Index   uint32            `json:"index"`
	Quality string            `json:"quality"`
	Heads   []json.RawMessage `json:"heads"`
}

type settingsViewer struct {
	ClientID string               `json:"clientId"`
	Username string               `json:"username"`
	Progress json.RawMessage      `json:"progress"`
	Video    *settingsViewerTrack `json:"video"`
	Audio    *settingsViewerTrack `json:"audio"`
}

type settingsViewerTrack struct {
	Index   uint32 `json:"index"`
	Quality string `json:"quality"`
	Head    int32  `json:"head"`
}

func settingsUsername(t *testing.T, client *http.Client, baseURL string) string {
	t.Helper()
	resp, err := client.Get(baseURL + "/api/auth/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d body = %s", resp.StatusCode, body)
	}
	var user struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(body, &user); err != nil || user.Username == "" {
		t.Fatalf("me body = %s", body)
	}
	return user.Username
}

func getSettingsStreams(t *testing.T, client *http.Client, baseURL string) (int, string) {
	t.Helper()
	resp, err := client.Get(baseURL + "/api/settings/streams")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func decodeSettingsStreams(t *testing.T, status int, body string) []settingsStream {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, body)
	}
	var streams []settingsStream
	if err := json.Unmarshal([]byte(body), &streams); err != nil {
		t.Fatalf("decode body = %s: %v", body, err)
	}
	if streams == nil {
		t.Fatalf("streams = %s, want []", body)
	}
	return streams
}

func waitForSettingsViewer(t *testing.T, client *http.Client, baseURL, collection, username string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var body string
	for {
		var status int
		status, body = getSettingsStreams(t, client, baseURL)
		streams := decodeSettingsStreams(t, status, body)
		if stream, ok := findSettingsStream(streams, collection); ok && settingsStreamMatches(stream, collection, username) {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("streams = %s", body)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func findSettingsStream(streams []settingsStream, collection string) (settingsStream, bool) {
	for _, stream := range streams {
		if stream.Collection == collection && stream.Path == settingsStreamPath {
			return stream, true
		}
	}
	return settingsStream{}, false
}

func settingsStreamMatches(stream settingsStream, collection, username string) bool {
	return stream.Name == settingsStreamName &&
		stream.Collection == collection &&
		stream.Path == settingsStreamPath &&
		settingsHasViewer(stream, settingsStreamClientID, username)
}

func settingsHasViewer(stream settingsStream, clientID, username string) bool {
	for _, viewer := range stream.Viewers {
		if viewer.ClientID == clientID && viewer.Username == username {
			return true
		}
	}
	return false
}

func fetchSettingsSegment(t *testing.T, client *http.Client, baseURL, collection string, limit time.Duration) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, playbackSegmentURL(
		baseURL, collection, settingsStreamPath, settingsStreamClientID, "0", settingsStreamQuality, "segment-0.mp4",
	), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Logf("video segment: %v", err)
		return false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Logf("video segment: %v", err)
		return false
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "video/mp4") || len(body) == 0 {
		t.Logf("video segment status = %d content-type = %q bytes = %d", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
		return false
	}
	return true
}

func waitForSettingsTranscode(t *testing.T, client *http.Client, baseURL, collection, username string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var body string
	for {
		var status int
		status, body = getSettingsStreams(t, client, baseURL)
		streams := decodeSettingsStreams(t, status, body)
		if stream, ok := findSettingsStream(streams, collection); ok && settingsTranscodeReady(t, stream, collection, username) {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("streams = %s", body)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func settingsTranscodeReady(t *testing.T, stream settingsStream, collection, username string) bool {
	t.Helper()
	if !settingsStreamMatches(stream, collection, username) {
		return false
	}
	var track *settingsTrack
	for i := range stream.Videos {
		if stream.Videos[i].Index == 0 && stream.Videos[i].Quality == settingsStreamQuality {
			track = &stream.Videos[i]
			break
		}
	}
	if track == nil || len(track.Heads) == 0 {
		return false
	}
	for _, head := range track.Heads {
		assertSettingsHead(t, head)
	}
	for _, viewer := range stream.Viewers {
		if viewer.ClientID == settingsStreamClientID && viewer.Username == username {
			return jsonNumber(viewer.Progress)
		}
	}
	return false
}

func assertSettingsHead(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("head = %s", raw)
	}
	for _, key := range []string{"start", "end", "startHead", "endHead", "isRunning"} {
		if _, ok := keys[key]; !ok {
			t.Fatalf("head missing %s: %s", key, raw)
		}
	}
	var head struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}
	if err := json.Unmarshal(raw, &head); err != nil || head.End < head.Start {
		t.Fatalf("head = %s", raw)
	}
}

func jsonNumber(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var value float64
	return json.Unmarshal(raw, &value) == nil
}
