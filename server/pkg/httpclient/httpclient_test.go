package httpclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPostRetriesThenReturnsBody(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			http.Error(w, "boom", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: ok\n\n")
	}))
	defer srv.Close()

	c := NewHTTPClient(nil, 1, DefaultRetryConditionFunc, 0)
	resp, err := c.NewRequest(t.Context()).
		SetHeader("Accept", "text/event-stream").
		SetBody(map[string]string{"a": "b"}).
		Post(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d", hits.Load())
	}
	if resp.StatusCode != http.StatusOK || string(body) != "data: ok\n\n" {
		t.Fatalf("status = %d body = %q", resp.StatusCode, body)
	}
	if ct := resp.Request.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}
}

func TestGetNoRetryOnClientError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "nope", http.StatusBadRequest)
	}))
	defer srv.Close()

	resp, err := NewHTTPClient(nil, 2, DefaultRetryConditionFunc, time.Second).
		NewRequest(t.Context()).
		Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if hits.Load() != 1 || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("hits = %d status = %d", hits.Load(), resp.StatusCode)
	}
}
