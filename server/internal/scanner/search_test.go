package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/apperr"
)

func TestSearchVideosRecursive(t *testing.T) {
	root := t.TempDir()
	movies := filepath.Join(root, "movies")
	writeVideo(t, filepath.Join(movies, "top.mp4"), "top")
	writeVideo(t, filepath.Join(movies, "sub", "deep", "Nested.mkv"), "nested")
	writeVideo(t, filepath.Join(movies, ".hidden", "secret.mp4"), "hidden")
	writeVideo(t, filepath.Join(movies, ".dot.mp4"), "dot")
	writeVideo(t, filepath.Join(movies, "note.txt"), "text")

	hits, err := SearchVideos([]config.FolderConfig{{Name: "电影", Path: movies}}, "nested", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "电影/sub/deep/Nested.mkv" || hits[0].Name != "Nested.mkv" || hits[0].Folder != "电影" || hits[0].Size != int64(len("nested")) {
		t.Fatalf("hits = %+v", hits)
	}

	for _, query := range []string{"secret", "dot", "note", "no-such"} {
		hits, err = SearchVideos([]config.FolderConfig{{Name: "电影", Path: movies}}, query, 20)
		if err != nil || hits == nil || len(hits) != 0 {
			t.Fatalf("query %s: hits = %#v, err = %v", query, hits, err)
		}
	}
	if _, err := SearchVideos([]config.FolderConfig{{Name: "电影", Path: movies}}, "", 20); !errors.Is(err, apperr.ErrInvalidParams) {
		t.Fatalf("empty query err = %v", err)
	}
}

func TestSearchVideosLimit(t *testing.T) {
	root := t.TempDir()
	movies := filepath.Join(root, "movies")
	for i := 0; i < 31; i++ {
		writeVideo(t, filepath.Join(movies, filename(i)), "x")
	}
	folders := []config.FolderConfig{{Name: "电影", Path: movies}}

	hits, err := SearchVideos(folders, "m", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 20 || hits[0].Name != "m00.mp4" || hits[19].Name != "m19.mp4" {
		t.Fatalf("default limit hits = %d %+v", len(hits), hits)
	}

	hits, err = SearchVideos(folders, "m", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].Name != "m00.mp4" || hits[1].Name != "m01.mp4" {
		t.Fatalf("hits = %+v", hits)
	}

	hits, err = SearchVideos(folders, "m", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 30 || hits[29].Name != "m29.mp4" {
		t.Fatalf("len = %d, last = %+v", len(hits), hits[len(hits)-1])
	}
}

func TestSearchVideosStaysInConfiguredDirs(t *testing.T) {
	root := t.TempDir()
	movies := filepath.Join(root, "movies")
	outside := filepath.Join(root, "outside")
	other := filepath.Join(root, "other")
	outsideFile := filepath.Join(outside, "secret.mp4")
	writeVideo(t, outsideFile, "secret")
	writeVideo(t, filepath.Join(outside, "escape.mp4"), "escape")
	writeVideo(t, filepath.Join(other, "lost.mp4"), "lost")
	writeVideo(t, filepath.Join(movies, "keep.mp4"), "keep")
	if err := os.Symlink(outsideFile, filepath.Join(movies, "linked.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(movies, "linked-dir")); err != nil {
		t.Fatal(err)
	}

	folders := []config.FolderConfig{{Name: "电影", Path: movies}}
	for _, query := range []string{"secret", "escape", "lost", "linked"} {
		hits, err := SearchVideos(folders, query, 20)
		if err != nil || len(hits) != 0 {
			t.Fatalf("query %s: hits = %+v, err = %v", query, hits, err)
		}
	}

	hits, err := SearchVideos(folders, "keep", 20)
	if err != nil || len(hits) != 1 || hits[0].Path != "电影/keep.mp4" {
		t.Fatalf("hits = %+v, err = %v", hits, err)
	}

	if _, err := SearchVideos(folders, outsideFile, 20); !errors.Is(err, ErrPathForbidden) {
		t.Fatalf("absolute query err = %v", err)
	}
}

func writeVideo(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func filename(i int) string {
	return "m" + string([]byte{byte('0' + i/10), byte('0' + i%10)}) + ".mp4"
}
