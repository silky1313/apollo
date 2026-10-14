package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/silky/apollo/server/internal/scanner"
)

func TestInternalAgentRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "keep.mp4"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := New(&config.Config{
		Agent: config.AgentConfig{Token: "secret"},
		Video: config.MediaConfig{Folders: []config.FolderConfig{{Name: "电影", Path: dir}}},
	}, nil, nil, nil, nil)
	r := gin.New()
	r.Use(mid.Errors())
	h.RegisterRoutes(r)

	t.Run("missing token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("wrong token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "nope", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("empty configured token", func(t *testing.T) {
		empty := gin.New()
		empty.Use(mid.Errors())
		New(&config.Config{Agent: config.AgentConfig{}}, nil, nil, nil, nil).RegisterRoutes(empty)
		req := httptest.NewRequest(http.MethodGet, "/internal/agent/videos/search?query=keep", nil)
		req.Header.Set("Authorization", "Bearer ")
		w := httptest.NewRecorder()
		empty.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
	})
	t.Run("absolute query", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=/tmp/x.mp4", "secret", http.StatusForbidden, "media.path_forbidden")
	})
	t.Run("search", func(t *testing.T) {
		w := doInternal(r, "/internal/agent/videos/search?query=KEEP", "secret")
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		var hits []scanner.VideoHit
		if err := json.Unmarshal(w.Body.Bytes(), &hits); err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].Folder != "电影" || hits[0].Path != "电影/keep.mp4" || hits[0].Name != "keep.mp4" || hits[0].Size != 3 {
			t.Fatalf("hits = %+v", hits)
		}
	})
	t.Run("history requires user", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/history", "secret", http.StatusBadRequest, "common.invalid_params")
	})
}

func doInternal(r http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func expectInternal(t *testing.T, r http.Handler, path, token string, status int, code string) {
	t.Helper()
	w := doInternal(r, path, token)
	if w.Code != status {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != code {
		t.Fatalf("code = %q body = %s", body.Code, w.Body.Bytes())
	}
}
