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
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

type viewKey struct {
	videoCollection string
	path            string
}

type videoCollectionDetails struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type actionResponse struct {
	action   string
	response apiResponse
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
			seededHistory[viewKey{video.VideoCollection, video.Path}] = video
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
			"/videos/" + url.PathEscape(video.VideoCollection) + "/" + escapePath(dir),
			"/play/" + url.PathEscape(video.VideoCollection) + "/" + escapePath(video.Path),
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
		var videoCollections []struct {
			Name string `json:"name"`
		}
		response.decode(t, &videoCollections)

		expectedVideoCollections := make(map[string]bool)
		depths := make(map[int]bool)
		for _, video := range fixtures.All {
			expectedVideoCollections[video.VideoCollection] = true
			depths[strings.Count(video.Path, "/")] = true
		}
		foundVideoCollections := make(map[string]bool)
		for _, videoCollection := range videoCollections {
			foundVideoCollections[videoCollection.Name] = true
		}
		if len(foundVideoCollections) != len(expectedVideoCollections) {
			t.Errorf("video collection count=%d, want %d: %v", len(foundVideoCollections), len(expectedVideoCollections), foundVideoCollections)
		}
		for videoCollection := range expectedVideoCollections {
			if !foundVideoCollections[videoCollection] {
				t.Errorf("missing video collection %q", videoCollection)
			}
		}

		found := make(map[viewKey]bool)
		for videoCollection := range expectedVideoCollections {
			collectVideos(t, client, videoCollection, "", found)
		}
		for _, video := range fixtures.All {
			key := viewKey{video.VideoCollection, video.Path}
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

		response = client.get("/api/videos/stream?collection="+query(fixtures.GameOfThrones.VideoCollection)+"&path="+query(fixtures.GameOfThrones.Path), "Range", "bytes=0-9")
		expectStatus(t, response, http.StatusPartialContent)
		if len(response.body) != 10 {
			t.Fatalf("range body length=%d", len(response.body))
		}
	})

	t.Run("history", func(t *testing.T) {
		expectStatus(t, client.put("/api/videos/view_history", map[string]any{
			"collection":  fixtures.GameOfThrones.VideoCollection,
			"path":        fixtures.GameOfThrones.Path,
			"positionSec": fixtures.GameOfThrones.PositionSec,
			"durationSec": fixtures.GameOfThrones.DurationSec,
		}), http.StatusNoContent)
		response := client.get("/api/videos/view_history")
		expectStatus(t, response, http.StatusOK)
		var records []struct {
			VideoCollection string  `json:"collection"`
			Path            string  `json:"path"`
			PositionSec     float64 `json:"positionSec"`
			ResumeSec       float64 `json:"resumeSec"`
		}
		response.decode(t, &records)
		byPath := make(map[viewKey]struct {
			position float64
			resume   float64
		})
		for _, record := range records {
			byPath[viewKey{record.VideoCollection, record.Path}] = struct {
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

	t.Run("video collection settings", func(t *testing.T) {
		const (
			name        = "E2E 临时片库"
			renamed     = "E2E 重命名片库"
			path        = "/media/科幻电影"
			historyPath = "星际穿越.2014.mp4"
		)

		response := client.post("/api/settings/videos/collections", map[string]string{"name": name, "path": path})
		expectStatus(t, response, http.StatusCreated)
		var created videoCollectionDetails
		response.decode(t, &created)
		if created.ID == 0 || created.Name != name || created.Path != path {
			t.Fatalf("created video collection = %+v", created)
		}

		expectStatus(t, client.post("/api/settings/videos/collections", map[string]string{"name": name, "path": path}), http.StatusConflict)

		response = client.get("/api/settings/videos/collections")
		expectStatus(t, response, http.StatusOK)
		var videoCollections []videoCollectionDetails
		response.decode(t, &videoCollections)
		found := false
		for _, videoCollection := range videoCollections {
			if videoCollection == created {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("created video collection missing from settings: %+v", videoCollections)
		}

		expectStatus(t, client.put("/api/videos/view_history", map[string]any{
			"collection":  name,
			"path":        historyPath,
			"positionSec": 60,
			"durationSec": 10140,
		}), http.StatusNoContent)

		videoCollectionPath := "/api/settings/videos/collections/" + strconv.FormatUint(created.ID, 10)
		response = client.put(videoCollectionPath, map[string]string{"name": renamed, "path": path})
		expectStatus(t, response, http.StatusOK)
		var updated videoCollectionDetails
		response.decode(t, &updated)
		if updated.ID != created.ID || updated.Name != renamed || updated.Path != path {
			t.Fatalf("updated video collection = %+v", updated)
		}

		response = client.get("/api/videos/view_history?collection=" + query(renamed) + "&path=" + query(historyPath))
		expectStatus(t, response, http.StatusOK)
		var history struct {
			VideoCollection string `json:"collection"`
		}
		response.decode(t, &history)
		if history.VideoCollection != renamed {
			t.Fatalf("renamed history video collection = %q", history.VideoCollection)
		}

		expectStatus(t, client.delete(videoCollectionPath), http.StatusNoContent)
		expectStatus(t, client.get("/api/videos?collection="+query(renamed)), http.StatusNotFound)
		expectStatus(t, client.get("/api/videos/view_history?collection="+query(renamed)+"&path="+query(historyPath)), http.StatusNotFound)

		var collectionCount, historyCount int
		if err := database.QueryRow("SELECT COUNT(*) FROM video_collections WHERE id = ?", created.ID).Scan(&collectionCount); err != nil {
			t.Fatal(err)
		}
		if err := database.QueryRow("SELECT COUNT(*) FROM video_view_history WHERE video_collection_id = ?", created.ID).Scan(&historyCount); err != nil {
			t.Fatal(err)
		}
		if collectionCount != 0 || historyCount != 0 {
			t.Fatalf("deleted rows: collections=%d history=%d", collectionCount, historyCount)
		}

		response = client.post("/api/settings/videos/collections", map[string]string{"name": renamed, "path": path})
		expectStatus(t, response, http.StatusCreated)
		var recreated videoCollectionDetails
		response.decode(t, &recreated)
		if recreated.ID == created.ID {
			t.Fatalf("recreated video collection reused id %d", recreated.ID)
		}

		recreatedVideoCollectionPath := "/api/settings/videos/collections/" + strconv.FormatUint(recreated.ID, 10)
		start := make(chan struct{})
		results := make(chan actionResponse, 2)
		go func() {
			<-start
			results <- actionResponse{action: "progress", response: client.put("/api/videos/view_history", map[string]any{
				"collection":  renamed,
				"path":        historyPath,
				"positionSec": 90,
				"durationSec": 10140,
			})}
		}()
		go func() {
			<-start
			results <- actionResponse{action: "delete", response: client.delete(recreatedVideoCollectionPath)}
		}()
		close(start)

		for range 2 {
			result := <-results
			switch result.action {
			case "delete":
				expectStatus(t, result.response, http.StatusNoContent)
			case "progress":
				if result.response.status != http.StatusNoContent && result.response.status != http.StatusNotFound {
					t.Fatalf("concurrent progress status=%d body=%s", result.response.status, result.response.body)
				}
			}
		}
		if err := database.QueryRow("SELECT COUNT(*) FROM video_view_history WHERE video_collection_id = ?", recreated.ID).Scan(&historyCount); err != nil {
			t.Fatal(err)
		}
		if historyCount != 0 {
			t.Fatalf("concurrent delete left %d history rows", historyCount)
		}
	})

	t.Run("tool backends", func(t *testing.T) {
		internal := newAPIClient(t, devConfig.videoServerURL)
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
				videoCollection, _ := record["collection"].(string)
				path, _ := record["path"].(string)
				key := viewKey{videoCollection, path}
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

	t.Run("library search", func(t *testing.T) {
		response := client.get("/api/videos/search?query=" + query("星际穿越"))
		expectStatus(t, response, http.StatusOK)
		var hits []struct {
			CollectionName string `json:"collectionName"`
			Path           string `json:"path"`
			Name           string `json:"name"`
			IsDir          bool   `json:"isDir"`
		}
		response.decode(t, &hits)
		found := false
		for _, hit := range hits {
			if hit.CollectionName == "科幻电影" && hit.Path == "星际穿越.2014.mp4" && hit.Name == "星际穿越.2014.mp4" && !hit.IsDir {
				found = true
			}
		}
		if !found {
			t.Fatalf("library search hits=%s", response.body)
		}
	})

	t.Run("memories", func(t *testing.T) {
		internal := newAPIClient(t, devConfig.videoServerURL)
		authHeader := []string{"Authorization", "Bearer " + devConfig.agentToken}
		const (
			topic   = "avoid_horror"
			first   = "不要推荐恐怖片"
			updated = "可以看恐怖片"
		)
		type memory struct {
			Topic   string `json:"topic"`
			Content string `json:"content"`
		}
		find := func(t *testing.T, response apiResponse, want string) {
			t.Helper()
			expectStatus(t, response, http.StatusOK)
			var rows []memory
			response.decode(t, &rows)
			n := 0
			for _, row := range rows {
				if row.Topic != topic {
					continue
				}
				n++
				if row.Content != want {
					t.Fatalf("topic %s content=%q, want %q", topic, row.Content, want)
				}
			}
			if n != 1 {
				t.Fatalf("topic %s count=%d body=%s", topic, n, response.body)
			}
		}
		assertNoContent := func(t *testing.T, response apiResponse, content string) {
			t.Helper()
			var rows []memory
			response.decode(t, &rows)
			for _, row := range rows {
				if row.Content == content {
					t.Fatalf("content %q still present body=%s", content, response.body)
				}
			}
		}

		response := internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": first,
		}, authHeader...)
		find(t, response, first)
		find(t, client.get("/api/settings/memories"), first)
		find(t, internal.get(fmt.Sprintf("/internal/agent/memories?userId=%d", user.ID), authHeader...), first)

		response = internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": updated,
		}, authHeader...)
		find(t, response, updated)
		assertNoContent(t, response, first)
		settings := client.get("/api/settings/memories")
		find(t, settings, updated)
		assertNoContent(t, settings, first)
		agent := internal.get(fmt.Sprintf("/internal/agent/memories?userId=%d", user.ID), authHeader...)
		find(t, agent, updated)
		assertNoContent(t, agent, first)

		var count int
		if err := database.QueryRow(
			"SELECT COUNT(*) FROM user_memories WHERE user_id = ? AND topic = ?",
			user.ID, topic,
		).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("user_memories rows=%d, want 1", count)
		}

		deleted := internal.delete(
			fmt.Sprintf("/internal/agent/memories?userId=%d&topic=%s", user.ID, topic),
			authHeader...,
		)
		expectStatus(t, deleted, http.StatusOK)
		assertNoContent(t, deleted, updated)
		assertNoContent(t, client.get("/api/settings/memories"), updated)
		var afterDelete int
		if err := database.QueryRow(
			"SELECT COUNT(*) FROM user_memories WHERE user_id = ? AND topic = ?",
			user.ID, topic,
		).Scan(&afterDelete); err != nil {
			t.Fatal(err)
		}
		if afterDelete != 0 {
			t.Fatalf("user_memories rows=%d after delete, want 0", afterDelete)
		}
		gone := internal.delete(
			fmt.Sprintf("/internal/agent/memories?userId=%d&topic=%s", user.ID, topic),
			authHeader...,
		)
		expectStatus(t, gone, http.StatusOK)

		other := internal.get(fmt.Sprintf("/internal/agent/memories?userId=%d", user.ID+100000), authHeader...)
		expectStatus(t, other, http.StatusOK)
		var otherRows []memory
		other.decode(t, &otherRows)
		if otherRows == nil || len(otherRows) != 0 {
			t.Fatalf("other user memories=%s", other.body)
		}
		expectStatus(t, internal.get(fmt.Sprintf("/internal/agent/memories?userId=%d", user.ID)), http.StatusUnauthorized)
		expectStatus(t, internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": updated,
		}), http.StatusUnauthorized)
		expectStatus(t, internal.delete(
			fmt.Sprintf("/internal/agent/memories?userId=%d&topic=%s", user.ID, topic),
		), http.StatusUnauthorized)
		expectStatus(t, internal.delete("/internal/agent/memories?topic="+topic, authHeader...), http.StatusBadRequest)
		expectStatus(t, internal.delete(
			fmt.Sprintf("/internal/agent/memories?userId=%d&topic=%s", user.ID, "恐怖片"),
			authHeader...,
		), http.StatusBadRequest)
		expectStatus(t, internal.get("/internal/agent/memories", authHeader...), http.StatusBadRequest)
		expectStatus(t, internal.post("/internal/agent/memories", map[string]any{
			"topic":   topic,
			"content": updated,
		}, authHeader...), http.StatusBadRequest)
		for _, badTopic := range []string{"恐怖片", "", "Avoid_horror"} {
			expectStatus(t, internal.post("/internal/agent/memories", map[string]any{
				"userId":  user.ID,
				"topic":   badTopic,
				"content": updated,
			}, authHeader...), http.StatusBadRequest)
		}
		expectStatus(t, internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": "",
		}, authHeader...), http.StatusBadRequest)
		expectStatus(t, internal.post("/internal/agent/memories", map[string]any{
			"userId":  user.ID,
			"topic":   topic,
			"content": strings.Repeat("字", 201),
		}, authHeader...), http.StatusBadRequest)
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

func collectVideos(t *testing.T, client *apiClient, videoCollection, directory string, found map[viewKey]bool) {
	t.Helper()
	response := client.get("/api/videos?collection=" + query(videoCollection) + "&path=" + query(directory))
	expectStatus(t, response, http.StatusOK)
	var files []struct {
		Path  string `json:"path"`
		Size  int64  `json:"size"`
		IsDir bool   `json:"isDir"`
	}
	response.decode(t, &files)
	for _, file := range files {
		if file.IsDir {
			collectVideos(t, client, videoCollection, strings.TrimSuffix(file.Path, "/"), found)
			continue
		}
		if file.Size > 0 {
			found[viewKey{videoCollection, file.Path}] = true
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
