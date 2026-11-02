package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindVideos(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "科幻", "星际穿越.mp4"), "abcd")
	writeFile(t, filepath.Join(dir, "科幻", "Nested.MKV"), "ef")
	writeFile(t, filepath.Join(dir, "科幻", "note.txt"), "x")
	writeFile(t, filepath.Join(dir, "科幻", ".hidden.mp4"), "h")
	writeFile(t, filepath.Join(dir, ".secret", "隐藏.mp4"), "s")
	if err := os.Mkdir(filepath.Join(dir, "伪装.mp4"), 0o755); err != nil {
		t.Fatal(err)
	}

	hits, err := findVideos(dir, "星际", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "科幻/星际穿越.mp4" || hits[0].Name != "星际穿越.mp4" || hits[0].Size != 4 {
		t.Fatalf("hits = %+v", hits)
	}

	hits, err = findVideos(dir, "nested", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "科幻/Nested.MKV" || hits[0].Size != 2 {
		t.Fatalf("hits = %+v", hits)
	}

	hits, err = findVideos(dir, ".mp4", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Name != "星际穿越.mp4" {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestFindVideosLimit(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.mp4"), "a")
	writeFile(t, filepath.Join(dir, "b.mp4"), "b")

	hits, err := findVideos(dir, ".mp4", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Name != "a.mp4" {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestFindVideosFollowsSymlinksInsideRoot(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "keep.mp4"), "ab")
	outside := filepath.Join(t.TempDir(), "outside.mp4")
	writeFile(t, outside, "out")
	if err := os.Symlink(outside, filepath.Join(dir, "leak.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "keep.mp4"), filepath.Join(dir, "alias.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "目录.mp4")); err != nil {
		t.Fatal(err)
	}

	hits, err := findVideos(dir, ".mp4", 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, hit := range hits {
		got[hit.Name] = hit.Size
	}
	if got["keep.mp4"] != 2 || got["alias.mp4"] != 2 || len(got) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestFindVideosMissingRoot(t *testing.T) {
	_, err := findVideos(filepath.Join(t.TempDir(), "missing"), ".mp4", 10)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListFilesUsesSymlinkTargetSize(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "target.mp4"), "target content")
	if err := os.Symlink("target.mp4", filepath.Join(dir, "alias.mp4")); err != nil {
		t.Fatal(err)
	}

	files, err := listFiles(dir, "", kindVideo)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name == "alias.mp4" {
			if file.Size != int64(len("target content")) {
				t.Fatalf("alias size = %d", file.Size)
			}
			return
		}
	}
	t.Fatalf("alias not found: %+v", files)
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
