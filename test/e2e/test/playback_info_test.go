//go:build dev

package devtest

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
)

func TestPlaybackInfo(t *testing.T) {
	client, _ := loginTestUser(t, devConfig)
	video := fixtures.TrueDetective
	infoPath := playbackInfoPath(video.VideoCollection, video.Path)

	t.Run("requires authentication", func(t *testing.T) {
		response := newAPIClient(t, devConfig.baseURL).get(playbackInfoPath("x", "x.mp4"))
		expectAPIError(t, response, http.StatusUnauthorized, "auth.unauthorized")
	})

	t.Run("validates required query", func(t *testing.T) {
		paths := []string{
			"/api/videos/playback/info",
			"/api/videos/playback/info?collection=" + query(video.VideoCollection),
			"/api/videos/playback/info?path=" + query(video.Path),
		}
		for _, path := range paths {
			t.Run(path, func(t *testing.T) {
				expectAPIError(t, client.get(path), http.StatusBadRequest, "common.invalid_params")
			})
		}
	})

	t.Run("returns missing collection", func(t *testing.T) {
		response := client.get(playbackInfoPath("__apollo_missing_collection__", video.Path))
		expectAPIError(t, response, http.StatusNotFound, "video_collection.not_found")
	})

	t.Run("rejects invalid media paths", func(t *testing.T) {
		cases := []struct {
			path   string
			status int
			code   string
		}{
			{path: "../outside.mp4", status: http.StatusBadRequest, code: "common.invalid_params"},
			{path: "missing.mp4", status: http.StatusNotFound, code: "media.file_not_found"},
			{path: "not-video.txt", status: http.StatusBadRequest, code: "media.not_video"},
		}
		for _, testCase := range cases {
			t.Run(testCase.path, func(t *testing.T) {
				response := client.get(playbackInfoPath(video.VideoCollection, testCase.path))
				expectAPIError(t, response, testCase.status, testCase.code)
			})
		}
	})

	t.Run("returns stable media info", func(t *testing.T) {
		first := expectMediaInfo(t, client.get(infoPath), video)
		second := expectMediaInfo(t, client.get(infoPath), video)
		if !reflect.DeepEqual(comparableMediaInfo(second), comparableMediaInfo(first)) {
			t.Fatalf("second info = %+v, want %+v", second, first)
		}
	})

	t.Run("supports concurrent requests", func(t *testing.T) {
		const workers = 4
		responses := make([]apiResponse, workers)
		var group sync.WaitGroup
		group.Add(workers)
		for i := range workers {
			go func() {
				defer group.Done()
				responses[i] = client.get(infoPath)
			}()
		}
		group.Wait()
		bodies := make([]mediaInfoBody, workers)
		for i, response := range responses {
			bodies[i] = expectMediaInfo(t, response, video)
		}
		for i := 1; i < workers; i++ {
			if bodies[i].SHA != bodies[0].SHA {
				t.Fatalf("sha = %s, want %s", bodies[i].SHA, bodies[0].SHA)
			}
		}
	})

	t.Run("refreshes external subtitles", func(t *testing.T) {
		subtitlePath := externalSubtitlePath(t, video)
		name := filepath.Base(subtitlePath)
		created := false
		if _, err := os.Stat(subtitlePath); os.IsNotExist(err) {
			if err := os.WriteFile(subtitlePath, []byte("1\n00:00:00,000 --> 00:00:01,000\nApollo\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			created = true
			t.Cleanup(func() {
				_ = os.Remove(subtitlePath)
			})
		} else if err != nil {
			t.Fatal(err)
		}

		body := expectMediaInfo(t, client.get(infoPath), video)
		matched := matchingExternalSubtitle(t, body.Subtitles, name)
		if len(matched) != 1 {
			t.Fatalf("external subtitles = %+v", body.Subtitles)
		}
		subtitle := matched[0]
		if subtitle.Index != nil || subtitle.Path != nil {
			t.Fatalf("external subtitle = %+v", subtitle)
		}
		if subtitle.Language == nil || *subtitle.Language != "zh-CN" || !subtitle.IsForced {
			t.Fatalf("external subtitle = %+v", subtitle)
		}

		if !created {
			return
		}
		if err := os.Remove(subtitlePath); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		body = expectMediaInfo(t, client.get(infoPath), video)
		if len(matchingExternalSubtitle(t, body.Subtitles, name)) != 0 {
			t.Fatalf("subtitle remained after delete: %+v", body.Subtitles)
		}
	})
}

type mediaInfoBody struct {
	Collection string  `json:"collection"`
	Path       string  `json:"path"`
	SHA        string  `json:"sha"`
	Extension  string  `json:"extension"`
	MIMECodec  *string `json:"mimeCodec"`
	Size       int64   `json:"size"`
	Duration   float64 `json:"duration"`
	Container  *string `json:"container"`
	Versions   struct {
		Info int32 `json:"info"`
	} `json:"versions"`
	Videos    []indexedTrack      `json:"videos"`
	Audios    []indexedTrack      `json:"audios"`
	Subtitles []mediaSubtitleBody `json:"subtitles"`
	Fonts     []string            `json:"fonts"`
	Chapters  []struct{}          `json:"chapters"`
}

type indexedTrack struct {
	Index uint32 `json:"index"`
}

type mediaSubtitleBody struct {
	Index      *uint32 `json:"index"`
	Language   *string `json:"language"`
	IsForced   bool    `json:"isForced"`
	IsExternal bool    `json:"isExternal"`
	Path       *string `json:"path"`
	Link       *string `json:"link"`
}

func comparableMediaInfo(body mediaInfoBody) mediaInfoBody {
	body.Versions.Info = 0
	return body
}

func expectMediaInfo(t *testing.T, response apiResponse, video fixtureVideo) mediaInfoBody {
	t.Helper()
	expectStatus(t, response, http.StatusOK)
	if response.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", response.header.Get("Cache-Control"))
	}
	var body mediaInfoBody
	response.decode(t, &body)
	if body.Collection != video.VideoCollection || body.Path != video.Path {
		t.Fatalf("media identity = %s %s", body.Collection, body.Path)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(body.SHA) {
		t.Fatalf("sha = %q", body.SHA)
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(video.Path)), ".")
	if strings.ToLower(body.Extension) != extension {
		t.Fatalf("extension = %q, want %q", body.Extension, extension)
	}
	if body.Size <= 0 {
		t.Fatalf("size = %d", body.Size)
	}
	if body.Duration < 0 {
		t.Fatalf("duration = %v", body.Duration)
	}
	if body.Versions.Info != 1 {
		t.Fatalf("info version = %d", body.Versions.Info)
	}
	if len(body.Videos) == 0 || body.Audios == nil || body.Subtitles == nil || body.Fonts == nil || body.Chapters == nil {
		t.Fatalf("media lists = %+v", body)
	}
	for i, item := range body.Videos {
		if item.Index != uint32(i) {
			t.Fatalf("video indexes = %+v", body.Videos)
		}
	}
	for i, item := range body.Audios {
		if item.Index != uint32(i) {
			t.Fatalf("audio indexes = %+v", body.Audios)
		}
	}
	for _, subtitle := range body.Subtitles {
		if subtitle.Path != nil {
			t.Fatalf("subtitle path = %+v", subtitle)
		}
	}
	return body
}

func expectAPIError(t *testing.T, response apiResponse, status int, code string) {
	t.Helper()
	expectStatus(t, response, status)
	var body struct {
		Code string `json:"code"`
	}
	response.decode(t, &body)
	if body.Code != code {
		t.Fatalf("code = %q, want %q", body.Code, code)
	}
}

func playbackInfoPath(collection, mediaPath string) string {
	return "/api/videos/playback/info?collection=" + query(collection) + "&path=" + query(mediaPath)
}

func externalSubtitlePath(t *testing.T, video fixtureVideo) string {
	t.Helper()
	logical := filepath.Join(devConfig.mediaDir, video.VideoCollection, filepath.FromSlash(video.Path))
	resolved, err := filepath.EvalSymlinks(logical)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(resolved, filepath.Ext(resolved)) + ".zh-CN.forced.srt"
}

func matchingExternalSubtitle(t *testing.T, subtitles []mediaSubtitleBody, name string) []mediaSubtitleBody {
	t.Helper()
	suffix := "/ext-" + url.PathEscape(name)
	matched := make([]mediaSubtitleBody, 0, 1)
	for _, subtitle := range subtitles {
		if !subtitle.IsExternal || subtitle.Link == nil {
			continue
		}
		parsed, err := url.Parse(*subtitle.Link)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(parsed.EscapedPath(), suffix) {
			matched = append(matched, subtitle)
		}
	}
	return matched
}
