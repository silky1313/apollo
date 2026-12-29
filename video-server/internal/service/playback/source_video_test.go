package playback

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveVideoSource(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "movie.mkv")
	if err := os.WriteFile(videoPath, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	modifiedAt := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(videoPath, modifiedAt, modifiedAt); err != nil {
		t.Fatal(err)
	}

	source, err := resolveVideoSource(root, "movie.mkv")
	if err != nil {
		t.Fatal(err)
	}
	realVideoPath, err := filepath.EvalSymlinks(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	if source.Path != realVideoPath || source.RelativePath != "movie.mkv" || source.Size != 5 {
		t.Fatalf("source = %+v", source)
	}
	if source.SHA != sourceSHA(realVideoPath, source.ModifiedAt) {
		t.Fatalf("sha = %q", source.SHA)
	}

	changedAt := modifiedAt.Add(time.Second)
	if err := os.Chtimes(videoPath, changedAt, changedAt); err != nil {
		t.Fatal(err)
	}
	changed, err := resolveVideoSource(root, "movie.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if changed.SHA == source.SHA {
		t.Fatal("sha did not change with mtime")
	}
}

func TestResolveVideoSourceUnescapesMissingHTMLPath(t *testing.T) {
	root := t.TempDir()
	actualPath := "C'è ancora domani.mkv"
	if err := os.WriteFile(filepath.Join(root, actualPath), []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}

	source, err := resolveVideoSource(root, "C&#39;è ancora domani.mkv")
	if err != nil {
		t.Fatal(err)
	}
	direct, err := resolveVideoSource(root, actualPath)
	if err != nil {
		t.Fatal(err)
	}
	if source.Path != direct.Path || source.RelativePath != actualPath || source.SHA != direct.SHA {
		t.Fatalf("source = %+v, direct = %+v", source, direct)
	}
}

func TestResolveVideoSourcePrefersLiteralHTMLEntityPath(t *testing.T) {
	root := t.TempDir()
	literalPath := "C&#39;è.mkv"
	for _, name := range []string{literalPath, "C'è.mkv"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	source, err := resolveVideoSource(root, literalPath)
	if err != nil {
		t.Fatal(err)
	}
	if source.RelativePath != literalPath {
		t.Fatalf("relative path = %q, want %q", source.RelativePath, literalPath)
	}
}

func TestResolveVideoSourceRejectsUnsafePaths(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.mkv")
	if err := os.WriteFile(outside, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.mkv")); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, "directory.mkv")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		err  error
	}{
		{name: "empty", path: "", err: ErrInvalidSourcePath},
		{name: "parent", path: "../outside.mkv", err: ErrInvalidSourcePath},
		{name: "absolute", path: outside, err: ErrInvalidSourcePath},
		{name: "backslash absolute", path: `\tmp\outside.mkv`, err: ErrInvalidSourcePath},
		{name: "HTML encoded parent", path: "..&sol;outside.mkv", err: ErrInvalidSourcePath},
		{name: "HTML encoded absolute", path: "&sol;tmp&sol;outside.mkv", err: ErrInvalidSourcePath},
		{name: "symlink escape", path: "escape.mkv", err: ErrSourceForbidden},
		{name: "unsupported extension", path: "movie.txt", err: ErrSourceNotVideo},
		{name: "missing", path: "missing.mkv", err: ErrSourceNotFound},
		{name: "directory", path: "directory.mkv", err: ErrSourceNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveVideoSource(root, tt.path)
			if !errors.Is(err, tt.err) {
				t.Fatalf("error = %v, want %v", err, tt.err)
			}
		})
	}
}

func TestResolveVideoSourceAllowsSymlinkInsideCollection(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real.mkv")
	if err := os.WriteFile(target, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "alias.mkv")); err != nil {
		t.Fatal(err)
	}

	source, err := resolveVideoSource(root, "alias.mkv")
	if err != nil {
		t.Fatal(err)
	}
	direct, err := resolveVideoSource(root, "real.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if source.Path != direct.Path || source.SHA != direct.SHA || source.RelativePath != "alias.mkv" {
		t.Fatalf("source = %+v, direct = %+v", source, direct)
	}
}
