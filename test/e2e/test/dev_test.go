//go:build dev

package devtest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

type viewKey struct {
	collection string
	path       string
}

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
	fixtures = newMediaFixtures()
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
	seededHistory := make(map[viewKey]fixtureVideo)
	for _, video := range fixtures.All {
		if video.DurationSec > 0 {
			seededHistory[viewKey{video.Collection, video.Path}] = video
		}
	}
	if len(seededHistory) != 16 {
		t.Fatalf("history fixture count=%d, want 16", len(seededHistory))
	}

	t.Run("auth", func(t *testing.T) {
		response := client.get("/api/auth/me")
		expectStatus(t, response, http.StatusOK)
		if !strings.Contains(string(response.body), devConfig.username) {
			t.Fatalf("auth response=%s", response.body)
		}
	})

	t.Run("spa routes", func(t *testing.T) {
		video := fixtures.GameOfThrones
		dir := video.Path[:strings.LastIndex(video.Path, "/")]
		routes := []string{
			"/",
			"/videos",
			"/videos/" + url.PathEscape(video.Collection) + "/" + escapePath(dir),
			"/play/" + url.PathEscape(video.Collection) + "/" + escapePath(video.Path),
			"/agent",
			"/agent/00000000-0000-0000-0000-000000000000",
			"/settings",
		}
		for _, route := range routes {
			response := client.get(route)
			expectStatus(t, response, http.StatusOK)
			if !strings.Contains(string(response.body), `<div id="root">`) {
				t.Errorf("route %s body is not SPA index.html", route)
			}
		}
	})

	t.Run("media", func(t *testing.T) {
		response := client.get("/api/videos/collections")
		expectStatus(t, response, http.StatusOK)
		var collections []struct {
			Name string `json:"name"`
		}
		response.decode(t, &collections)

		expectedCollections := make(map[string]bool)
		depths := make(map[int]bool)
		for _, video := range fixtures.All {
			expectedCollections[video.Collection] = true
			depths[strings.Count(video.Path, "/")] = true
		}
		foundCollections := make(map[string]bool)
		for _, collection := range collections {
			foundCollections[collection.Name] = true
		}
		if len(foundCollections) != len(expectedCollections) {
			t.Errorf("collection count=%d, want %d: %v", len(foundCollections), len(expectedCollections), foundCollections)
		}
		for collection := range expectedCollections {
			if !foundCollections[collection] {
				t.Errorf("missing collection %q", collection)
			}
		}

		found := make(map[viewKey]bool)
		for collection := range expectedCollections {
			collectVideos(t, client, collection, "", found)
		}
		for _, video := range fixtures.All {
			key := viewKey{video.Collection, video.Path}
			if !found[key] {
				t.Errorf("missing media fixture %+v", key)
			}
		}
		if len(found) != len(fixtures.All) {
			t.Errorf("media count=%d, want %d", len(found), len(fixtures.All))
		}
		for depth := 0; depth <= 5; depth++ {
			if !depths[depth] {
				t.Errorf("missing media path depth %d", depth)
			}
		}

		response = client.get("/api/videos/stream?collection="+query(fixtures.GameOfThrones.Collection)+"&path="+query(fixtures.GameOfThrones.Path), "Range", "bytes=0-9")
		expectStatus(t, response, http.StatusPartialContent)
		if len(response.body) != 10 {
			t.Fatalf("range body length=%d", len(response.body))
		}
	})

	t.Run("history", func(t *testing.T) {
		expectStatus(t, client.put("/api/videos/view_history", map[string]any{
			"collection":  fixtures.GameOfThrones.Collection,
			"path":        fixtures.GameOfThrones.Path,
			"positionSec": fixtures.GameOfThrones.PositionSec,
			"durationSec": fixtures.GameOfThrones.DurationSec,
		}), http.StatusNoContent)
		response := client.get("/api/videos/view_history")
		expectStatus(t, response, http.StatusOK)
		var records []struct {
			Collection  string  `json:"collection"`
			Path        string  `json:"path"`
			PositionSec float64 `json:"positionSec"`
			ResumeSec   float64 `json:"resumeSec"`
		}
		response.decode(t, &records)
		byPath := make(map[viewKey]struct {
			position float64
			resume   float64
		})
		for _, record := range records {
			byPath[viewKey{record.Collection, record.Path}] = struct {
				position float64
				resume   float64
			}{position: record.PositionSec, resume: record.ResumeSec}
		}
		for key, video := range seededHistory {
			got, ok := byPath[key]
			if !ok {
				t.Errorf("missing seeded history %+v", key)
				continue
			}
			resume := video.PositionSec
			if video.Ended || video.PositionSec < 5 {
				resume = 0
			}
			if got.position != video.PositionSec || got.resume != resume {
				t.Errorf("history %+v=%+v, want position=%v resume=%v", key, got, video.PositionSec, resume)
			}
		}
	})

	t.Run("tool backends", func(t *testing.T) {
		internal := newAPIClient(t, devConfig.serverURL)
		authHeader := []string{"Authorization", "Bearer " + devConfig.agentToken}

		response := internal.get(
			fmt.Sprintf("/internal/agent/video_view_history?userId=%d", user.ID),
			authHeader...,
		)
		expectStatus(t, response, http.StatusOK)
		var history struct {
			Watching      []map[string]any `json:"watching"`
			Finished      []map[string]any `json:"finished"`
			BarelyWatched []map[string]any `json:"barelyWatched"`
		}
		response.decode(t, &history)
		byPath := make(map[viewKey]string)
		counts := make(map[string]int)
		for bucket, records := range map[string][]map[string]any{
			"watching":      history.Watching,
			"finished":      history.Finished,
			"barelyWatched": history.BarelyWatched,
		} {
			for _, record := range records {
				collection, _ := record["collection"].(string)
				path, _ := record["path"].(string)
				key := viewKey{collection, path}
				if _, seeded := seededHistory[key]; !seeded {
					continue
				}
				if previous, duplicate := byPath[key]; duplicate {
					t.Errorf("duplicate seeded history %+v in %s and %s", key, previous, bucket)
				}
				byPath[key] = bucket
				counts[bucket]++
			}
		}
		for key, video := range seededHistory {
			want := "watching"
			if video.Ended {
				want = "finished"
			} else if video.PositionSec < 30 {
				want = "barelyWatched"
			}
			got, ok := byPath[key]
			if !ok {
				t.Errorf("missing seeded tool history %+v", key)
			} else if got != want {
				t.Errorf("tool history %+v bucket=%s, want %s", key, got, want)
			}
		}
		if counts["watching"] != 6 || counts["finished"] != 6 || counts["barelyWatched"] != 4 {
			t.Errorf("seeded history tool counts=%v, want watching=6 finished=6 barelyWatched=4", counts)
		}

		for _, keyword := range []string{"星际穿越", "奥本海默", "千与千寻", "盗梦空间", "敦刻尔克", "风之谷", "权力的游戏"} {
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

func collectVideos(t *testing.T, client *apiClient, collection, directory string, found map[viewKey]bool) {
	t.Helper()
	response := client.get("/api/videos?collection=" + query(collection) + "&path=" + query(directory))
	expectStatus(t, response, http.StatusOK)
	var files []struct {
		Path  string `json:"path"`
		Size  int64  `json:"size"`
		IsDir bool   `json:"isDir"`
	}
	response.decode(t, &files)
	for _, file := range files {
		if file.IsDir {
			collectVideos(t, client, collection, strings.TrimSuffix(file.Path, "/"), found)
			continue
		}
		if file.Size > 0 {
			found[viewKey{collection, file.Path}] = true
		}
	}
}

// escapePath 逐段转义，与前端路由拼法一致。
func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func decodeJSONText(t *testing.T, text string, out any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), out); err != nil {
		t.Fatalf("decode tool result %q: %v", text, err)
	}
}
