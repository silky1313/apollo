package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/handler"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func TestMain(m *testing.M) {
	if err := i18n.Load("../../../locales"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestRoutePaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := NewRouter(&config.Config{}, handler.New(nil, nil, nil, nil, nil, nil, nil))
	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, path := range []string{
		"POST /api/auth/login",
		"GET /api/auth/me",
		"GET /api/videos",
		"GET /api/videos/search",
		"GET /api/videos/collections",
		"GET /api/videos/stream",
		"GET /api/videos/playback/info",
		"GET /api/videos/playback/master.m3u8",
		"GET /api/videos/playback/subtitle/:name",
		"GET /api/videos/playback/attachment/:name",
		"GET /api/videos/playback/:video/:quality/index.m3u8",
		"GET /api/videos/playback/audio/:audio/:quality/index.m3u8",
		"GET /api/videos/playback/:video/:quality/:chunk",
		"GET /api/videos/playback/audio/:audio/:quality/:chunk",
		"GET /api/videos/view_history",
		"PUT /api/videos/view_history",
		"GET /api/settings/videos/collections",
		"POST /api/settings/videos/collections",
		"PUT /api/settings/videos/collections/:id",
		"DELETE /api/settings/videos/collections/:id",
		"GET /api/settings/memories",
		"GET /api/settings/streams",
		"GET /internal/agent/videos/search",
		"GET /internal/agent/video_view_history",
		"GET /internal/agent/memories",
		"POST /internal/agent/memories",
		"DELETE /internal/agent/memories",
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
			return nil, apperr.ErrPathForbidden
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
	r := NewRouter(cfg, handler.New(cfg, nil, nil, videos, nil, nil, nil))

	t.Run("missing token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("wrong token", func(t *testing.T) {
		expectInternal(t, r, "/internal/agent/videos/search?query=keep", "nope", http.StatusUnauthorized, "agent.unauthorized")
	})
	t.Run("empty configured token", func(t *testing.T) {
		emptyCfg := &config.Config{}
		empty := NewRouter(emptyCfg, handler.New(emptyCfg, nil, nil, stubVideoService{}, nil, nil, nil))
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

func TestProtectedVideoSearch(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "jwt-secret"
	token, err := mid.Generate(secret, time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	videos := stubVideoService{search: func(_ context.Context, query string, _ int) ([]dto.VideoSearchResult, error) {
		if query != "动物城" {
			t.Fatalf("query = %q", query)
		}
		return []dto.VideoSearchResult{
			{VideoCollectionName: "电影", Path: "keep.mp4", Name: "keep.mp4", Size: 3},
			{VideoCollectionName: "电影", Path: "疯狂动物城/", Name: "疯狂动物城/", IsDir: true},
		}, nil
	}}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	r := NewRouter(cfg, handler.New(cfg, nil, nil, videos, nil, nil, nil))

	denied := doVideoCollectionRequest(r, http.MethodGet, "/api/videos/search?query="+url.QueryEscape("动物城"), "", "")
	if denied.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body = %s", denied.Code, denied.Body.Bytes())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(denied.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "auth.unauthorized" {
		t.Fatalf("code = %q", body.Code)
	}

	w := doVideoCollectionRequest(r, http.MethodGet, "/api/videos/search?query="+url.QueryEscape("动物城"), "", token)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
	}
	var hits []dto.VideoSearchResult
	if err := json.Unmarshal(w.Body.Bytes(), &hits); err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].Name != "keep.mp4" || hits[0].IsDir || hits[1].Name != "疯狂动物城/" || !hits[1].IsDir || hits[1].Path != "疯狂动物城/" {
		t.Fatalf("hits = %+v", hits)
	}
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
	r := NewRouter(cfg, handler.New(cfg, nil, nil, nil, svc, nil, nil))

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
			return nil, apperr.ErrVideoCollectionNameTaken
		},
		update: func(context.Context, uint64, dto.UpdateVideoCollectionParams) (*dto.VideoCollectionResult, error) {
			return nil, apperr.ErrVideoCollectionNotFound
		},
		delete: func(context.Context, uint64) error { return apperr.ErrVideoCollectionNotFound },
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	r := NewRouter(cfg, handler.New(cfg, nil, nil, nil, svc, nil, nil))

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

func (stubUsers) ListUsernames(context.Context, []uint64) (map[uint64]string, error) {
	panic("unexpected ListUsernames call")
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
		return NewRouter(cfg, handler.New(cfg, stubUsers{get: get}, nil, nil, nil, nil, nil))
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
			return nil, apperr.ErrUserNotFound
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

func TestPlaybackResourceRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const secret = "jwt-secret"
	token, err := mid.Generate(secret, time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}

	newRouter := func(playback stubPlaybackService) *gin.Engine {
		return NewRouter(cfg, handler.New(cfg, nil, nil, nil, nil, playback, nil))
	}
	request := func(r http.Handler, path string) *httptest.ResponseRecorder {
		return doVideoCollectionRequest(r, http.MethodGet, path, "", token)
	}

	t.Run("subtitle", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			subtitle: func(_ context.Context, params dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error) {
				if params.VideoCollection != "电影" || params.Path != "demo/a.mkv" || params.Name != "0.ass" || params.Format != "" {
					t.Fatalf("params = %+v", params)
				}
				return &dto.OpenedPlaybackFileResult{Reader: io.NopCloser(strings.NewReader("dialogue"))}, nil
			},
		})
		w := request(r, "/api/videos/playback/subtitle/0.ass?"+playbackResourceQuery(nil))
		if w.Code != http.StatusOK || w.Body.String() != "dialogue" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "text/plain" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("subtitle format", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			subtitle: func(_ context.Context, params dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error) {
				if params.Name != "ext-Movie.zh-CN.ass" || params.Format != "vtt" {
					t.Fatalf("params = %+v", params)
				}
				return &dto.OpenedPlaybackFileResult{Reader: io.NopCloser(strings.NewReader("WEBVTT"))}, nil
			},
		})
		query := url.Values{"format": {"vtt"}}
		w := request(r, "/api/videos/playback/subtitle/ext-Movie.zh-CN.ass?"+playbackResourceQuery(query))
		if w.Code != http.StatusOK || w.Body.String() != "WEBVTT" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "text/vtt; charset=utf-8" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("invalid subtitle query", func(t *testing.T) {
		r := newRouter(stubPlaybackService{})
		expectPlaybackError(t, request(r, "/api/videos/playback/subtitle/0.ass?collection=电影"), http.StatusBadRequest, "common.invalid_params")
		query := url.Values{"format": {"pdf"}}
		expectPlaybackError(t, request(r, "/api/videos/playback/subtitle/0.ass?"+playbackResourceQuery(query)), http.StatusBadRequest, "common.invalid_params")
	})

	t.Run("attachment", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			attachment: func(_ context.Context, params dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error) {
				if params.VideoCollection != "电影" || params.Path != "demo/a.mkv" || params.Name != "Arial.ttf" {
					t.Fatalf("params = %+v", params)
				}
				return &dto.OpenedPlaybackFileResult{Reader: io.NopCloser(strings.NewReader("font"))}, nil
			},
		})
		w := request(r, "/api/videos/playback/attachment/Arial.ttf?"+playbackResourceQuery(nil))
		if w.Code != http.StatusOK || w.Body.String() != "font" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "font/ttf" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("attachment sniff", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			attachment: func(context.Context, dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error) {
				return &dto.OpenedPlaybackFileResult{Reader: seekReadCloser{bytes.NewReader([]byte("\x89PNG\r\n\x1a\n"))}}, nil
			},
		})
		w := request(r, "/api/videos/playback/attachment/cover.bin?"+playbackResourceQuery(nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "image/png" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("service error", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			subtitle: func(context.Context, dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error) {
				return nil, errors.New("not implemented")
			},
			attachment: func(context.Context, dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error) {
				return nil, apperr.ErrPlaybackSourceChanged
			},
		})
		expectPlaybackError(t, request(r, "/api/videos/playback/subtitle/0.ass?"+playbackResourceQuery(nil)), http.StatusInternalServerError, "common.internal")
		expectPlaybackError(t, request(r, "/api/videos/playback/attachment/Arial.ttf?"+playbackResourceQuery(nil)), http.StatusGone, "playback.source_changed")
	})
}

func TestPlaybackStreamRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		secret   = "jwt-secret"
		clientID = "550e8400-e29b-41d4-a716-446655440000"
	)
	token, err := mid.Generate(secret, time.Hour, 42)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	newRouter := func(playback stubPlaybackService) *gin.Engine {
		return NewRouter(cfg, handler.New(cfg, nil, nil, nil, nil, playback, nil))
	}
	request := func(r http.Handler, path string) *httptest.ResponseRecorder {
		return doVideoCollectionRequest(r, http.MethodGet, path, "", token)
	}
	query := playbackStreamQuery(clientID)

	t.Run("master", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			master: func(_ context.Context, params dto.GetMasterParams) (string, error) {
				if params.VideoCollection != "电影" || params.Path != "demo/a.mkv" || params.ClientID != clientID {
					t.Fatalf("params = %+v", params)
				}
				return "#EXTM3U\n", nil
			},
		})
		masterQuery := url.Values{}
		masterQuery.Set("collection", "电影")
		masterQuery.Set("path", "demo/a.mkv")
		masterQuery.Set("clientId", clientID)
		w := request(r, "/api/videos/playback/master.m3u8?"+masterQuery.Encode())
		if w.Code != http.StatusOK || w.Body.String() != "#EXTM3U\n" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "application/vnd.apple.mpegurl" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("video index", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			videoIndex: func(_ context.Context, params dto.GetVideoIndexParams) (string, error) {
				if params.VideoCollection != "电影" || params.Path != "demo/a.mkv" || params.ClientID != clientID || params.Video != 0 || params.Quality != "720p" {
					t.Fatalf("params = %+v", params)
				}
				return "#EXTM3U\n", nil
			},
		})
		w := request(r, "/api/videos/playback/0/720p/index.m3u8?"+query)
		if w.Code != http.StatusOK || w.Body.String() != "#EXTM3U\n" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "application/vnd.apple.mpegurl" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("audio index", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			audioIndex: func(_ context.Context, params dto.GetAudioIndexParams) (string, error) {
				if params.Audio != 1 || params.Quality != "128k" {
					t.Fatalf("params = %+v", params)
				}
				return "#EXTM3U\n", nil
			},
		})
		w := request(r, "/api/videos/playback/audio/1/128k/index.m3u8?"+query)
		if w.Code != http.StatusOK || w.Body.String() != "#EXTM3U\n" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
	})

	t.Run("video segment", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			videoSegment: func(_ context.Context, params dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
				if params.Video != 0 || params.Quality != "original" || params.Init || params.Segment != 3 {
					t.Fatalf("params = %+v", params)
				}
				return openedSegment("segment-720p-0-3.mp4", "video"), nil
			},
		})
		w := request(r, "/api/videos/playback/0/original/segment-3.mp4?"+query)
		if w.Code != http.StatusOK || w.Body.String() != "video" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "video/mp4" {
			t.Fatalf("content type = %q", got)
		}
		if got := w.Header().Get("Content-Length"); got != "5" {
			t.Fatalf("content length = %q", got)
		}
		if got := w.Header().Get("Accept-Ranges"); got != "bytes" {
			t.Fatalf("accept ranges = %q", got)
		}
		if got := w.Header().Get("Last-Modified"); got != segmentModTime.UTC().Format(http.TimeFormat) {
			t.Fatalf("last modified = %q", got)
		}

		req := httptest.NewRequest(http.MethodGet, "/api/videos/playback/0/original/segment-3.mp4?"+query, nil)
		req.Header.Set("Range", "bytes=0-1")
		req.AddCookie(&http.Cookie{Name: mid.CookieName, Value: token})
		partial := httptest.NewRecorder()
		r.ServeHTTP(partial, req)
		if partial.Code != http.StatusPartialContent || partial.Body.String() != "vi" {
			t.Fatalf("status = %d body = %s", partial.Code, partial.Body.Bytes())
		}
		if got := partial.Header().Get("Content-Range"); got != "bytes 0-1/5" {
			t.Fatalf("content range = %q", got)
		}
	})

	t.Run("audio init", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			audioSegment: func(_ context.Context, params dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
				if params.Audio != 0 || params.Quality != "original" || !params.Init || params.Segment != 0 {
					t.Fatalf("params = %+v", params)
				}
				return openedSegment("init-128k-0.mp4", "audio"), nil
			},
		})
		w := request(r, "/api/videos/playback/audio/0/original/init.mp4?"+query)
		if w.Code != http.StatusOK || w.Body.String() != "audio" {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
		if got := w.Header().Get("Content-Type"); got != "video/mp4" {
			t.Fatalf("content type = %q", got)
		}
	})

	t.Run("client id header", func(t *testing.T) {
		r := newRouter(stubPlaybackService{
			videoIndex: func(_ context.Context, params dto.GetVideoIndexParams) (string, error) {
				if params.ClientID != clientID {
					t.Fatalf("client id = %q", params.ClientID)
				}
				return "#EXTM3U\n", nil
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/videos/playback/0/720p/index.m3u8?"+playbackStreamQuery(""), nil)
		req.Header.Set("X-CLIENT-ID", clientID)
		req.AddCookie(&http.Cookie{Name: mid.CookieName, Value: token})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body = %s", w.Code, w.Body.Bytes())
		}
	})

	t.Run("invalid", func(t *testing.T) {
		r := newRouter(stubPlaybackService{})
		expectPlaybackError(t, request(r, "/api/videos/playback/master.m3u8?collection=电影&path=demo/a.mkv"), http.StatusBadRequest, "playback.invalid_client_id")
		expectPlaybackError(t, request(r, "/api/videos/playback/0/720p/index.m3u8?"+playbackStreamQuery("")), http.StatusBadRequest, "playback.invalid_client_id")
		expectPlaybackError(t, request(r, "/api/videos/playback/0/nope/index.m3u8?"+query), http.StatusBadRequest, "playback.invalid_quality")
		expectPlaybackError(t, request(r, "/api/videos/playback/audio/0/nope/index.m3u8?"+query), http.StatusBadRequest, "playback.invalid_quality")
		expectPlaybackError(t, request(r, "/api/videos/playback/x/720p/index.m3u8?"+query), http.StatusBadRequest, "common.invalid_params")
		expectPlaybackError(t, request(r, "/api/videos/playback/0/720p/segment-01.mp4?"+query), http.StatusBadRequest, "common.invalid_params")
		expectPlaybackError(t, request(r, "/api/videos/playback/0/720p/index.m3u8?collection=电影&clientId="+clientID), http.StatusBadRequest, "common.invalid_params")
	})
}

func playbackStreamQuery(clientID string) string {
	query := url.Values{}
	query.Set("collection", "电影")
	query.Set("path", "demo/a.mkv")
	if clientID != "" {
		query.Set("clientId", clientID)
	}
	return query.Encode()
}

func playbackResourceQuery(extra url.Values) string {
	query := url.Values{}
	query.Set("collection", "电影")
	query.Set("path", "demo/a.mkv")
	for key, values := range extra {
		for _, value := range values {
			query.Add(key, value)
		}
	}
	return query.Encode()
}

func expectPlaybackError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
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

type seekReadCloser struct {
	*bytes.Reader
}

func (seekReadCloser) Close() error { return nil }

var segmentModTime = time.Date(2026, 11, 14, 3, 4, 5, 0, time.UTC)

func openedSegment(name, body string) *dto.OpenedPlaybackSegmentResult {
	content := []byte(body)
	return &dto.OpenedPlaybackSegmentResult{
		Reader: seekReadCloser{bytes.NewReader(content)},
		Info: segmentInfo{
			name:    name,
			size:    int64(len(content)),
			modTime: segmentModTime,
		},
	}
}

type segmentInfo struct {
	name    string
	size    int64
	modTime time.Time
}

func (s segmentInfo) Name() string       { return s.name }
func (s segmentInfo) Size() int64        { return s.size }
func (s segmentInfo) Mode() os.FileMode  { return 0o644 }
func (s segmentInfo) ModTime() time.Time { return s.modTime }
func (s segmentInfo) IsDir() bool        { return false }
func (s segmentInfo) Sys() any           { return nil }

type stubPlaybackService struct {
	subtitle     func(context.Context, dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error)
	attachment   func(context.Context, dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error)
	master       func(context.Context, dto.GetMasterParams) (string, error)
	videoIndex   func(context.Context, dto.GetVideoIndexParams) (string, error)
	audioIndex   func(context.Context, dto.GetAudioIndexParams) (string, error)
	videoSegment func(context.Context, dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error)
	audioSegment func(context.Context, dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error)
}

func (stubPlaybackService) GetMediaInfo(context.Context, dto.GetMediaInfoParams) (*dto.MediaInfoResult, error) {
	panic("unexpected GetMediaInfo call")
}

func (s stubPlaybackService) GetSubtitle(
	ctx context.Context,
	params dto.GetPlaybackSubtitleParams,
) (*dto.OpenedPlaybackFileResult, error) {
	if s.subtitle == nil {
		panic("unexpected GetSubtitle call")
	}
	return s.subtitle(ctx, params)
}

func (s stubPlaybackService) GetAttachment(
	ctx context.Context,
	params dto.GetPlaybackAttachmentParams,
) (*dto.OpenedPlaybackFileResult, error) {
	if s.attachment == nil {
		panic("unexpected GetAttachment call")
	}
	return s.attachment(ctx, params)
}

func (s stubPlaybackService) GetMaster(ctx context.Context, params dto.GetMasterParams) (string, error) {
	if s.master == nil {
		panic("unexpected GetMaster call")
	}
	return s.master(ctx, params)
}

func (s stubPlaybackService) GetVideoIndex(ctx context.Context, params dto.GetVideoIndexParams) (string, error) {
	if s.videoIndex == nil {
		panic("unexpected GetVideoIndex call")
	}
	return s.videoIndex(ctx, params)
}

func (s stubPlaybackService) GetAudioIndex(ctx context.Context, params dto.GetAudioIndexParams) (string, error) {
	if s.audioIndex == nil {
		panic("unexpected GetAudioIndex call")
	}
	return s.audioIndex(ctx, params)
}

func (s stubPlaybackService) GetVideoSegment(
	ctx context.Context,
	params dto.GetVideoSegmentParams,
) (*dto.OpenedPlaybackSegmentResult, error) {
	if s.videoSegment == nil {
		panic("unexpected GetVideoSegment call")
	}
	return s.videoSegment(ctx, params)
}

func (s stubPlaybackService) GetAudioSegment(
	ctx context.Context,
	params dto.GetAudioSegmentParams,
) (*dto.OpenedPlaybackSegmentResult, error) {
	if s.audioSegment == nil {
		panic("unexpected GetAudioSegment call")
	}
	return s.audioSegment(ctx, params)
}

func (stubPlaybackService) ListRunningStreams() []dto.PlaybackStreamStatusResult {
	return nil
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
