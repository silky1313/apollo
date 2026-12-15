package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindVideos(t *testing.T) {
	t.Run("folder name", func(t *testing.T) {
		root := t.TempDir()
		writeVideo(t, root, "疯狂动物城/一个复杂的文件名.mp4")
		hits := mustFind(t, root, "疯狂动物城")
		want := []videoHit{{Path: "疯狂动物城/", Name: "疯狂动物城/", IsDir: true}}
		assertHits(t, hits, want)
	})

	t.Run("folder skips inner file", func(t *testing.T) {
		root := t.TempDir()
		writeVideo(t, root, "疯狂动物城/疯狂动物城.mkv")
		hits := mustFind(t, root, "疯狂动物城")
		want := []videoHit{{Path: "疯狂动物城/", Name: "疯狂动物城/", IsDir: true}}
		assertHits(t, hits, want)
	})

	t.Run("file when parent misses", func(t *testing.T) {
		root := t.TempDir()
		writeVideo(t, root, "其他/星际穿越.mp4")
		hits := mustFind(t, root, "星际穿越")
		info, err := os.Stat(filepath.Join(root, "其他", "星际穿越.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		want := []videoHit{{Path: "其他/星际穿越.mp4", Name: "星际穿越.mp4", Size: info.Size()}}
		assertHits(t, hits, want)
	})

	t.Run("hidden path", func(t *testing.T) {
		root := t.TempDir()
		writeVideo(t, root, ".疯狂动物城/一个复杂的文件名.mp4")
		writeVideo(t, root, "公开/.隐藏.mp4")
		hits := mustFind(t, root, "隐藏")
		if len(hits) != 0 {
			t.Fatalf("hits = %+v", hits)
		}
	})
}

func writeVideo(t *testing.T, root, rel string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustFind(t *testing.T, root, query string) []videoHit {
	t.Helper()
	hits, err := findVideos(root, query, 20)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func assertHits(t *testing.T, got, want []videoHit) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("hits = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("hits = %+v, want %+v", got, want)
		}
	}
}
