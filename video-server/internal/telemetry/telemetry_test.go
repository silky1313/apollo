package telemetry

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

func TestExportHTTP(t *testing.T) {
	cases := map[string]bool{
		"/api/auth/login":                                 true,
		"/api/videos":                                     true,
		"/api/videos/search":                              true,
		"/api/videos/playback/info":                       true,
		"/api/videos/playback/master.m3u8":                true,
		"/api/videos/playback/0/720p/index.m3u8":          true,
		"/api/videos/playback/audio/1/128k/index.m3u8":    true,
		"/api/settings/streams":                           true,
		"/internal/agent/videos/search":                   true,
		"/api/videos/playback/0/720p/init.mp4":            false,
		"/api/videos/playback/0/720p/3.m4s":               false,
		"/api/videos/playback/audio/1/128k/init.mp4":      false,
		"/api/videos/playback/subtitle/foo.vtt":           false,
		"/api/videos/playback/attachment/font.ttf":        false,
		"/health":                                         false,
	}
	for path, want := range cases {
		if got := ExportHTTP(path); got != want {
			t.Errorf("%s: got %v want %v", path, got, want)
		}
	}
}

func TestEnsureTraceKeepsIncomingID(t *testing.T) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	req := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	ctx := otel.GetTextMapPropagator().Extract(req.Context(), propagation.HeaderCarrier(req.Header))
	ctx = EnsureTrace(ctx)
	if got := TraceID(ctx); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("trace id = %s", got)
	}
}

func TestEnsureTraceGeneratesID(t *testing.T) {
	ctx := EnsureTrace(t.Context())
	if TraceID(ctx) == "" {
		t.Fatal("missing generated trace id")
	}
}
