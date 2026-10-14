package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const chatID = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"

func TestSendMessage(t *testing.T) {
	var got sendRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/movie/chats/"+chatID+"/messages" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"content\":\"hi\"}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	resp, err := New(srv.URL).SendMessage(t.Context(), chatID, 42, "有没有诺兰的片子")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "data: {\"content\":\"hi\"}\n\ndata: [DONE]\n\n" {
		t.Fatalf("status = %d body = %q", resp.StatusCode, body)
	}
	if got.UserID != 42 || got.Content != "有没有诺兰的片子" {
		t.Fatalf("request = %+v", got)
	}
}

func TestMessagesAndDelete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("userId") != "42" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, "[]")
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("method %s", r.Method)
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	body, err := c.Messages(t.Context(), chatID, 42)
	if err != nil || string(body) != "[]" {
		t.Fatalf("messages %q %v", body, err)
	}
	if err := c.DeleteChat(t.Context(), chatID, 42); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteBusy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusConflict)
	}))
	defer srv.Close()
	if err := New(srv.URL).DeleteChat(t.Context(), chatID, 42); err != ErrBusy {
		t.Fatalf("err = %v", err)
	}
}

func TestSendMessageMissingURL(t *testing.T) {
	if _, err := New("").SendMessage(t.Context(), chatID, 1, "hi"); err == nil {
		t.Fatal("expected error")
	}
}
