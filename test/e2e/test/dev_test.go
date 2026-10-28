//go:build dev

package devtest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	devConfig testConfig
	fixtures  mediaFixtures
	database  *sql.DB
)

func TestMain(m *testing.M) {
	var err error
	devConfig, err = loadTestConfig()
	if err != nil {
		exitWithError(err)
	}
	fixtures = newMediaFixtures(devConfig)
	if err := waitReady(devConfig.baseURL, 30*time.Second); err != nil {
		exitWithError(err)
	}
	database, err = openDatabase(devConfig)
	if err != nil {
		exitWithError(err)
	}
	code := m.Run()
	database.Close()
	os.Exit(code)
}

func TestDevFeatures(t *testing.T) {
	client, user := loginTestUser(t, devConfig)

	t.Run("auth", func(t *testing.T) {
		response := client.get("/api/auth/me")
		expectStatus(t, response, http.StatusOK)
		if !strings.Contains(string(response.body), devConfig.username) {
			t.Fatalf("auth response=%s", response.body)
		}
	})

	t.Run("media", func(t *testing.T) {
		response := client.get("/api/config")
		expectStatus(t, response, http.StatusOK)
		if !strings.Contains(string(response.body), devConfig.folderName) {
			t.Fatalf("config response=%s", response.body)
		}

		found := make(map[string]bool)
		categories := map[string]bool{}
		for _, video := range fixtures.All {
			categories[video.Category] = true
		}
		for category := range categories {
			response = client.get("/api/videos?path=" + query(devConfig.folderName+"/"+category))
			expectStatus(t, response, http.StatusOK)
			var files []struct {
				Path string `json:"path"`
				Size int64  `json:"size"`
			}
			response.decode(t, &files)
			for _, file := range files {
				if file.Size > 0 {
					found[file.Path] = true
				}
			}
		}
		for _, video := range fixtures.All {
			if !found[video.Path] {
				t.Errorf("missing media fixture %s", video.Path)
			}
		}
		if len(found) != len(fixtures.All) {
			t.Errorf("media count=%d, want %d", len(found), len(fixtures.All))
		}

		response = client.get("/api/videos/stream?path="+query(fixtures.GameOfThrones.Path), "Range", "bytes=0-9")
		expectStatus(t, response, http.StatusPartialContent)
		if len(response.body) != 10 {
			t.Fatalf("range body length=%d", len(response.body))
		}
	})

	t.Run("history", func(t *testing.T) {
		expectStatus(t, client.post("/api/videos/history/progress", map[string]any{
			"path":        fixtures.GameOfThrones.Path,
			"positionSec": fixtures.GameOfThrones.PositionSec,
			"durationSec": fixtures.GameOfThrones.DurationSec,
		}), http.StatusNoContent)
		response := client.get("/api/videos/history")
		expectStatus(t, response, http.StatusOK)
		var records []struct {
			Path        string  `json:"path"`
			PositionSec float64 `json:"positionSec"`
			ResumeSec   float64 `json:"resumeSec"`
		}
		response.decode(t, &records)
		byPath := make(map[string]struct {
			position float64
			resume   float64
		})
		for _, record := range records {
			byPath[record.Path] = struct {
				position float64
				resume   float64
			}{position: record.PositionSec, resume: record.ResumeSec}
		}
		if len(byPath) != 16 {
			t.Errorf("seeded history count=%d, want 16", len(byPath))
		}
		if got := byPath[fixtures.GameOfThrones.Path]; got.position != 1500 || got.resume != 1500 {
			t.Errorf("Game of Thrones history=%+v", got)
		}
		if got := byPath[fixtures.Shameless.Path]; got.position != 3600 || got.resume != 0 {
			t.Errorf("Shameless history=%+v", got)
		}
	})

	t.Run("tool backends", func(t *testing.T) {
		internal := newAPIClient(t, devConfig.serverURL)
		authHeader := []string{"Authorization", "Bearer " + devConfig.agentToken}

		response := internal.get(
			fmt.Sprintf("/internal/agent/history?userId=%d", user.ID),
			authHeader...,
		)
		expectStatus(t, response, http.StatusOK)
		var history struct {
			Watching      []map[string]any `json:"watching"`
			Finished      []map[string]any `json:"finished"`
			BarelyWatched []map[string]any `json:"barelyWatched"`
		}
		response.decode(t, &history)
		if len(history.Watching) != 6 || len(history.Finished) != 6 || len(history.BarelyWatched) != 4 {
			t.Fatalf("history tool data=%s", response.body)
		}

		for _, keyword := range []string{"星际穿越", "奥本海默", "真探", "盗梦空间", "千与千寻"} {
			response = internal.get("/internal/agent/videos/search?query="+query(keyword), authHeader...)
			expectStatus(t, response, http.StatusOK)
			var hits []map[string]any
			response.decode(t, &hits)
			if len(hits) == 0 {
				t.Fatalf("search %q data=%s", keyword, response.body)
			}
		}
	})

	t.Logf("保留测试账号 %s，媒体目录 %s，userId=%d", devConfig.username, filepathForLog(), user.ID)
}

func openDatabase(cfg testConfig) (*sql.DB, error) {
	dsn := mysql.NewConfig()
	dsn.User = cfg.mysqlUser
	dsn.Passwd = cfg.mysqlPassword
	dsn.Net = "tcp"
	dsn.Addr = cfg.mysqlHost + ":" + cfg.mysqlPort
	dsn.DBName = cfg.mysqlDatabase
	dsn.ParseTime = true
	dsn.Timeout = 5 * time.Second
	db, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect dev mysql: %w", err)
	}
	return db, nil
}

func exitWithError(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func filepathForLog() string {
	return devConfig.mediaDir
}

func decodeJSONText(t *testing.T, text string, out any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), out); err != nil {
		t.Fatalf("decode tool result %q: %v", text, err)
	}
}
