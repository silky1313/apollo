package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/silky/apollo/server/internal/scanner"
	"github.com/silky/apollo/server/internal/user"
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
	}, nil, nil)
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
		New(&config.Config{Agent: config.AgentConfig{}}, nil, nil).RegisterRoutes(empty)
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

type stubUsers struct {
	get func(context.Context, uint64) (*user.User, error)
}

func (s stubUsers) Register(context.Context, string, string) (*user.User, error) {
	panic("unexpected Register call")
}

func (s stubUsers) Login(context.Context, string, string) (*user.User, error) {
	panic("unexpected Login call")
}

func (s stubUsers) Get(ctx context.Context, id uint64) (*user.User, error) {
	return s.get(ctx, id)
}

func TestInternalAuthVerify(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		internalToken = "secret"
		jwtSecret     = "jwt-secret"
		userID        = uint64(42)
	)
	token, err := auth.Generate(jwtSecret, time.Hour, userID)
	if err != nil {
		t.Fatal(err)
	}

	newRouter := func(get func(context.Context, uint64) (*user.User, error)) *gin.Engine {
		r := gin.New()
		r.Use(mid.Errors())
		New(&config.Config{
			Agent: config.AgentConfig{Token: internalToken},
			Auth:  config.AuthConfig{JWTSecret: jwtSecret},
		}, stubUsers{get: get}, nil).RegisterRoutes(r)
		return r
	}

	t.Run("valid", func(t *testing.T) {
		r := newRouter(func(_ context.Context, id uint64) (*user.User, error) {
			return &user.User{ID: id}, nil
		})
		w := doVerify(r, internalToken, token)
		if w.Code != http.StatusOK || w.Body.String() != `{"userId":42}` {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
	})

	tests := []struct {
		name  string
		token string
		get   func(context.Context, uint64) (*user.User, error)
	}{
		{name: "missing cookie", get: func(context.Context, uint64) (*user.User, error) {
			t.Fatal("user lookup should not run")
			return nil, nil
		}},
		{name: "invalid cookie", token: "invalid", get: func(context.Context, uint64) (*user.User, error) {
			t.Fatal("user lookup should not run")
			return nil, nil
		}},
		{name: "user deleted", token: token, get: func(context.Context, uint64) (*user.User, error) {
			return nil, user.ErrNotFound
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doVerify(newRouter(tt.get), internalToken, tt.token)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
			}
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != "auth.unauthorized" {
				t.Fatalf("code = %q body = %s", body.Code, w.Body.Bytes())
			}
		})
	}
}

func doVerify(r http.Handler, internalToken, cookieToken string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/internal/auth/verify", nil)
	req.Header.Set("Authorization", "Bearer "+internalToken)
	if cookieToken != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: cookieToken})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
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
