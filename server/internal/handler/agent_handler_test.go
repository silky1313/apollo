package handler

import (
	"strings"
	"testing"
)

func TestConsumeSSE(t *testing.T) {
	var tail []byte
	var done bool
	parts := []string{"data: {\"content\":\"hi\"}\n\n", "data: [DO", "NE]\n\n"}
	for _, part := range parts {
		if done {
			t.Fatal("done early")
		}
		tail, done = consumeSSE(tail, []byte(part))
	}
	if !done {
		t.Fatal("marker split across chunks was missed")
	}
	if _, done = consumeSSE(nil, []byte("data: {\"content\":\"data: [DONE]\"}\n\n")); done {
		t.Fatal("content is not the done marker")
	}
	if !strings.Contains(sseDoneMarker, "[DONE]") {
		t.Fatal(sseDoneMarker)
	}
}
