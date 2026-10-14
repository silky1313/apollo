package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMovieChat(t *testing.T) {
	var got chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/movie/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"content\":\"hi\"}\n\n")
	}))
	defer srv.Close()

	resp, err := New(srv.URL).MovieChat(t.Context(), []Message{{Role: "user", Content: "推荐一部"}}, 7)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "data: {\"content\":\"hi\"}\n\n" {
		t.Fatalf("status = %d body = %q", resp.StatusCode, body)
	}
	if got.UserID != 7 || len(got.Messages) != 1 || got.Messages[0].Content != "推荐一部" {
		t.Fatalf("request = %+v", got)
	}
}

func TestMovieChatMissingURL(t *testing.T) {
	if _, err := New("").MovieChat(t.Context(), nil, 0); err == nil {
		t.Fatal("expected error")
	}
}
