package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/handler"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
	"github.com/silky1313/apollo/video-server/internal/service"
)

func TestMain(m *testing.M) {
	if err := i18n.Load("../../../locales"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestRoutePaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := NewRouter(&config.Config{}, handler.New(nil, nil, nil, nil, nil, nil))
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, path := range []string{
		"POST /api/auth/login",
		"GET /api/auth/me",
		"GET /api/videos",
		"GET /api/videos/collections",
		"GET /api/videos/stream",
		"GET /api/videos/playback/info",
		"GET /api/videos/playback/subtitle/:name",
		"GET /api/videos/view_history",
		"PUT /api/videos/view_history",
		"GET /api/settings/videos/collections",
		"POST /api/settings/videos/collections",
		"PUT /api/settings/videos/collections/:id",
		"DELETE /api/settings/videos/collections/:id",
		"GET /internal/agent/videos/search",
		"GET /internal/agent/video_view_history",
	} {
		if !got[path] {
			t.Errorf("missing %s", path)
		}
	}
}

func TestInternalAgentRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Agent: config.AgentConfig{Token: "secret"}}
	videos := stubVideoService{search: func(_ context.Context, query string, _ int) ([]dto.VideoSearchResult, error) {
		switch query {
		case "/tmp/x.mp4":
			return nil, service.ErrPathForbidden
		case "KEEP":
			return []dto.VideoSearchResult{{
				VideoCollectionName: "电影",
				Path:                "keep.mp4",
				Name:                "keep.mp4",
				Size:                3,
			}}, nil
		default:
			t.Fatalf("unexpected query %q", query)
			return nil, nil
		}
	}}
	r := NewRouter(cfg, handler.New(cfg, nil, nil, videos, nil, nil))

	t.Run("missing token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("wrong token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "nope", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("empty configured token", func(t *testing.T) {
		emptyCfg := &config.Config{}
		empty := NewRouter(emptyCfg, handler.New(emptyCfg, nil, nil, stubVideoService{}, nil, nil))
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
		var hits []dto.VideoSearchResult
		if err := json.Unmarshal(w.Body.Bytes(), &hits); err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].VideoCollectionName != "电影" || hits[0].Path != "keep.mp4" || hits[0].Name != "keep.mp4" || hits[0].Size != 3 {
			t.Fatalf("hits = %+v", hits)
		}
	})
	t.Run("history requires user", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/video_view_history", "secret", http.StatusBadRequest, "common.invalid_params")
	})
}

type stubVideoService struct {
	search func(context.Context, string, int) ([]dto.VideoSearchResult, error)
}

func (stubVideoService) ListVideoCollections(context.Context) ([]dto.VideoCollectionNameResult, error) {
	panic("unexpected ListVideoCollections call")
}

func (stubVideoService) ListVideos(context.Context, string, string) ([]dto.VideoResult, error) {
	panic("unexpected ListVideos call")
}

func (stubVideoService) OpenVideo(context.Context, string, string) (*dto.OpenedMediaResult, error) {
	panic("unexpected OpenVideo call")
}

func (stubVideoService) ReadSubtitle(context.Context, string, string) (*dto.SubtitleResult, error) {
	panic("unexpected ReadSubtitle call")
}

func (s stubVideoService) SearchVideos(
	ctx context.Context,
	query string,
	limit int,
) ([]dto.VideoSearchResult, error) {
	return s.search(ctx, query, limit)
}

type stubVideoCollectionService struct {
	list   func(context.Context) ([]dto.VideoCollectionResult, error)
	create func(context.Context, dto.CreateVideoCollectionParams) (*dto.VideoCollectionResult, error)
	update func(context.Context, uint64, dto.UpdateVideoCollectionParams) (*dto.VideoCollectionResult, error)
	delete func(context.Context, uint64) error
}

func (s stubVideoCollectionService) List(ctx context.Context) ([]dto.VideoCollectionResult, error) {
	return s.list(ctx)
}

func (s stubVideoCollectionService) Create(
	ctx context.Context,
	in dto.CreateVideoCollectionParams,
) (*dto.VideoCollectionResult, error) {
	return s.create(ctx, in)
}

func (s stubVideoCollectionService) Update(
	ctx context.Context,
	id uint64,
	in dto.UpdateVideoCollectionParams,
) (*dto.VideoCollectionResult, error) {
	return s.update(ctx, id, in)
}

func (s stubVideoCollectionService) Delete(ctx context.Context, id uint64) error {
	return s.delete(ctx, id)
}

func TestVideoCollectionRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "jwt-secret"
	token, err := mid.Generate(secret, time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	svc := stubVideoCollectionService{
		list: func(context.Context) ([]dto.VideoCollectionResult, error) {
			return []dto.VideoCollectionResult{{ID: 1, Name: "电影", Path: "/media"}}, nil
		},
		create: func(_ context.Context, in dto.CreateVideoCollectionParams) (*dto.VideoCollectionResult, error) {
			return &dto.VideoCollectionResult{ID: 2, Name: in.Name, Path: in.Path}, nil
		},
		update: func(_ context.Context, id uint64, in dto.UpdateVideoCollectionParams) (*dto.VideoCollectionResult, error) {
			return &dto.VideoCollectionResult{ID: id, Name: in.Name, Path: in.Path}, nil
		},
		delete: func(context.Context, uint64) error { return nil },
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	r := NewRouter(cfg, handler.New(cfg, nil, nil, nil, svc, nil))

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		want   string
	}{
		{name: "list", method: http.MethodGet, path: "/api/settings/videos/collections", status: http.StatusOK,
			want: `[{"id":1,"name":"电影","path":"/media"}]`},
		{name: "create", method: http.MethodPost, path: "/api/settings/videos/collections",
			body: `{"name":"纪录片","path":"/docs"}`, status: http.StatusCreated,
			want: `{"id":2,"name":"纪录片","path":"/docs"}`},
		{name: "update", method: http.MethodPut, path: "/api/settings/videos/collections/7",
			body: `{"name":"动画","path":"/anime"}`, status: http.StatusOK,
			want: `{"id":7,"name":"动画","path":"/anime"}`},
		{name: "delete", method: http.MethodDelete, path: "/api/settings/videos/collections/7", status: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := doVideoCollectionRequest(r, tt.method, tt.path, tt.body, token)
			if w.Code != tt.status || w.Body.String() != tt.want {
				t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
			}
		})
	}

	w := doVideoCollectionRequest(r, http.MethodGet, "/api/settings/videos/collections", "", "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d body = %s", w.Code, w.Body.Bytes())
	}
}

func TestVideoCollectionRouteErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "jwt-secret"
	token, err := mid.Generate(secret, time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	svc := stubVideoCollectionService{
		list: func(context.Context) ([]dto.VideoCollectionResult, error) { return nil, nil },
		create: func(context.Context, dto.CreateVideoCollectionParams) (*dto.VideoCollectionResult, error) {
			return nil, service.ErrVideoCollectionNameTaken
		},
		update: func(context.Context, uint64, dto.UpdateVideoCollectionParams) (*dto.VideoCollectionResult, error) {
			return nil, service.ErrVideoCollectionNotFound
		},
		delete: func(context.Context, uint64) error { return service.ErrVideoCollectionNotFound },
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	r := NewRouter(cfg, handler.New(cfg, nil, nil, nil, svc, nil))

	tests := []struct {
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{method: http.MethodPost, path: "/api/settings/videos/collections", body: `{"name":"电影","path":"/media"}`,
			status: http.StatusConflict, code: "video_collection.name_taken"},
		{method: http.MethodPut, path: "/api/settings/videos/collections/9", body: `{"name":"电影","path":"/media"}`,
			status: http.StatusNotFound, code: "video_collection.not_found"},
		{method: http.MethodDelete, path: "/api/settings/videos/collections/9",
			status: http.StatusNotFound, code: "video_collection.not_found"},
		{method: http.MethodDelete, path: "/api/settings/videos/collections/not-an-id",
			status: http.StatusBadRequest, code: "common.invalid_params"},
	}
	for _, tt := range tests {
		w := doVideoCollectionRequest(r, tt.method, tt.path, tt.body, token)
		if w.Code != tt.status {
			t.Fatalf("%s %s: status = %d body = %s", tt.method, tt.path, w.Code, w.Body.Bytes())
		}
		var body struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Code != tt.code {
			t.Fatalf("%s %s: code = %q", tt.method, tt.path, body.Code)
		}
	}
}

func doVideoCollectionRequest(r http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: mid.CookieName, Value: token})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

type stubUsers struct {
	get func(context.Context, uint64) (*dto.UserResult, error)
}

func (s stubUsers) Register(context.Context, string, string) (*dto.UserResult, error) {
	panic("unexpected Register call")
}

func (s stubUsers) Login(context.Context, string, string) (*dto.UserResult, error) {
	panic("unexpected Login call")
}

func (s stubUsers) Get(ctx context.Context, id uint64) (*dto.UserResult, error) {
	return s.get(ctx, id)
}

func TestInternalAuthVerify(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		internalToken = "secret"
		jwtSecret     = "jwt-secret"
		userID        = uint64(42)
	)
	token, err := mid.Generate(jwtSecret, time.Hour, userID)
	if err != nil {
		t.Fatal(err)
	}

	newRouter := func(get func(context.Context, uint64) (*dto.UserResult, error)) *gin.Engine {
		cfg := &config.Config{
			Agent: config.AgentConfig{Token: internalToken},
			Auth:  config.AuthConfig{JWTSecret: jwtSecret},
		}
		return NewRouter(cfg, handler.New(cfg, stubUsers{get: get}, nil, nil, nil, nil))
	}

	t.Run("valid", func(t *testing.T) {
		r := newRouter(func(_ context.Context, id uint64) (*dto.UserResult, error) {
			return &dto.UserResult{ID: id}, nil
		})
		w := doVerify(r, internalToken, token)
		if w.Code != http.StatusOK || w.Body.String() != `{"userId":42}` {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
	})

	tests := []struct {
		name  string
		token string
		get   func(context.Context, uint64) (*dto.UserResult, error)
	}{
		{name: "missing cookie", get: func(context.Context, uint64) (*dto.UserResult, error) {
			t.Fatal("user lookup should not run")
			return nil, nil
		}},
		{name: "invalid cookie", token: "invalid", get: func(context.Context, uint64) (*dto.UserResult, error) {
			t.Fatal("user lookup should not run")
			return nil, nil
		}},
		{name: "user deleted", token: token, get: func(context.Context, uint64) (*dto.UserResult, error) {
			return nil, service.ErrUserNotFound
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
		req.AddCookie(&http.Cookie{Name: mid.CookieName, Value: cookieToken})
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
