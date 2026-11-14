//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/silky1313/apollo/video-server/internal/server"
)

const e2ePort = 18081

func TestPlaybackResources(t *testing.T) {
	mediaDir := t.TempDir()
	metadataDir := t.TempDir()
	videoPath := filepath.Join(mediaDir, "movie.mp4")
	subtitlePath := filepath.Join(mediaDir, "movie.en.srt")
	if err := os.WriteFile(videoPath, []byte("fake-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	subtitle := "1\n00:00:01,000 --> 00:00:02,000\nhello\n"
	if err := os.WriteFile(subtitlePath, []byte(subtitle), 0o644); err != nil {
		t.Fatal(err)
	}
	sha, err := fileSHA(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	embeddedPath := filepath.Join(metadataDir, sha, "sub", "0.ass")
	if err := os.MkdirAll(filepath.Dir(embeddedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(embeddedPath, []byte("embedded-subtitle"), 0o644); err != nil {
		t.Fatal(err)
	}
	attachmentPath := filepath.Join(metadataDir, sha, "att", "Arial.ttf")
	if err := os.MkdirAll(filepath.Dir(attachmentPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attachmentPath, []byte("font-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	baseURL := startServer(t, metadataDir)
	client := newClient(t)
	register(t, client, baseURL)
	collection := "e2e" + strconv.FormatInt(time.Now().UnixNano(), 36)
	createCollection(t, client, baseURL, collection, mediaDir)

	t.Run("external", func(t *testing.T) {
		status, contentType, body := getResource(t, client, baseURL, "subtitle", "ext-movie.en.srt", collection, "movie.mp4", "")
		if status != http.StatusOK || !strings.Contains(body, "hello") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	})

	t.Run("convert vtt", func(t *testing.T) {
		status, contentType, body := getResource(t, client, baseURL, "subtitle", "ext-movie.en.srt", collection, "movie.mp4", "vtt")
		if status != http.StatusOK || !strings.Contains(contentType, "text/vtt") || !strings.Contains(body, "WEBVTT") || !strings.Contains(body, "hello") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	})

	t.Run("embedded", func(t *testing.T) {
		status, _, body := getResource(t, client, baseURL, "subtitle", "0.ass", collection, "movie.mp4", "")
		if status != http.StatusOK || body != "embedded-subtitle" {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})

	t.Run("attachment", func(t *testing.T) {
		status, contentType, body := getResource(t, client, baseURL, "attachment", "Arial.ttf", collection, "movie.mp4", "")
		if status != http.StatusOK || body != "font-bytes" || !strings.Contains(contentType, "font/ttf") {
			t.Fatalf("status = %d content-type = %q body = %s", status, contentType, body)
		}
	})

	t.Run("unsupported", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(mediaDir, "movie.en.txt"), []byte("nope"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, _, body := getResource(t, client, baseURL, "subtitle", "ext-movie.en.txt", collection, "movie.mp4", "")
		if status != http.StatusBadRequest || !strings.Contains(body, "playback.subtitle_unsupported") {
			t.Fatalf("status = %d body = %s", status, body)
		}
	})
}

func startServer(t *testing.T, metadataDir string) string {
	t.Helper()
	return startServerOn(t, metadataDir, e2ePort)
}

func startServerOn(t *testing.T, metadataDir string, port int) string {
	t.Helper()
	cfgPath := writeConfig(t, metadataDir, port)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Run(ctx, cfgPath)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("server stopped: %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("server did not stop")
		}
	})

	baseURL := "http://127.0.0.1:" + strconv.Itoa(port)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(baseURL + "/api/auth/me")
		if err == nil {
			resp.Body.Close()
			return baseURL
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("server did not start")
	return ""
}

func writeConfig(t *testing.T, metadataDir string, port int) string {
	t.Helper()
	dsn := mysqlDSN(t)
	locales := filepath.Join(moduleRoot(t), "locales")
	cfg := fmt.Sprintf(`video_server:
  port: %d
  cors:
    allowed_origins: []
playback:
  storage:
    metadata_dir: %q
agent:
  internal_token: e2e
mysql:
  dsn: %q
  max_open_conns: 4
  max_idle_conns: 2
  conn_max_life_time: 1h
  conn_max_idle_time: 10m
  log_level: silent
auth:
  jwt_secret: e2e-secret
  jwt_ttl: 1h
i18n:
  dir: %q
  default_lang: zh-CN
`, port, metadataDir, dsn, locales)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mysqlDSN(t *testing.T) string {
	t.Helper()
	env := parseEnvFile(t, filepath.Join(moduleRoot(t), ".env.local"))
	password := env["MYSQL_PASSWORD"]
	if password == "" {
		t.Fatal("MYSQL_PASSWORD is empty in .env.local")
	}
	user := envValue(env, "MYSQL_USER", "apollo")
	database := envValue(env, "MYSQL_DATABASE", "apollo")
	port := envValue(env, "MYSQL_PORT", "3306")
	return fmt.Sprintf("%s:%s@tcp(127.0.0.1:%s)/%s?parseTime=true&charset=utf8mb4", user, password, port, database)
}

func parseEnvFile(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		env[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return env
}

func envValue(env map[string]string, key, fallback string) string {
	if value := env[key]; value != "" {
		return value
	}
	return fallback
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func register(t *testing.T, client *http.Client, baseURL string) {
	t.Helper()
	username := "e2e" + strconv.FormatInt(time.Now().UnixNano(), 36)
	status, body := postJSON(t, client, baseURL+"/api/auth/register", map[string]string{
		"username": username,
		"password": "password1",
	})
	if status != http.StatusOK {
		t.Fatalf("register status = %d body = %s", status, body)
	}
}

func createCollection(t *testing.T, client *http.Client, baseURL, name, path string) {
	t.Helper()
	status, body := postJSON(t, client, baseURL+"/api/settings/videos/collections", map[string]string{
		"name": name,
		"path": path,
	})
	if status != http.StatusCreated {
		t.Fatalf("create collection status = %d body = %s", status, body)
	}
}

func getResource(t *testing.T, client *http.Client, baseURL, resource, name, collection, mediaPath, format string) (int, string, string) {
	t.Helper()
	query := url.Values{}
	query.Set("collection", collection)
	query.Set("path", mediaPath)
	if format != "" {
		query.Set("format", format)
	}
	target := fmt.Sprintf("%s/api/videos/playback/%s/%s?%s", baseURL, resource, url.PathEscape(name), query.Encode())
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

func postJSON(t *testing.T, client *http.Client, target string, payload any) (int, string) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Post(target, "application/json", bytes.NewReader(raw))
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

func fileSHA(path string) (string, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	hash := sha1.New()
	_, _ = hash.Write([]byte(path))
	_, _ = hash.Write([]byte(info.ModTime().String()))
	return hex.EncodeToString(hash.Sum(nil)), nil
}
