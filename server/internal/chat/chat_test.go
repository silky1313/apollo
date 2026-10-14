package chat

import (
	"strings"
	"testing"
)

func TestTitleFrom(t *testing.T) {
	if got := TitleFrom("  有没有诺兰的片子  "); got != "有没有诺兰的片子" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("片", titleRunes+1)
	got := TitleFrom("\n" + long + " ")
	if len([]rune(got)) != titleRunes || got != strings.Repeat("片", titleRunes) {
		t.Fatalf("got %q len %d", got, len([]rune(got)))
	}
}

func TestNewID(t *testing.T) {
	id, err := newID()
	if err != nil {
		t.Fatal(err)
	}
	if !ValidID(id) {
		t.Fatalf("id %q", id)
	}
	if ValidID("../etc/passwd") || ValidID("") || ValidID(id+" ") {
		t.Fatal("accepted invalid id")
	}
}
