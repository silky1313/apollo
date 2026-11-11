package playback

import (
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/store"
)

func TestCloneMediaInfoAggregatePreservesEmptyFonts(t *testing.T) {
	cloned := cloneMediaInfoAggregate(&dao.MediaInfoAggregate{
		Info: dao.MediaInfo{Fonts: []string{}},
	})
	if cloned.Info.Fonts == nil {
		t.Fatal("empty fonts became nil")
	}
}

func TestVideoMetadataExtractSubs(t *testing.T) {
	backend, err := store.NewFileStorageBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := backend.Close(); err != nil {
			t.Error(err)
		}
	})

	ffmpeg := filepath.Join(t.TempDir(), "ffmpeg")
	script := `#!/bin/sh
for arg in "$@"; do
	case "$arg" in
		*/att/*) printf 'font' > "$arg" ;;
		*/sub/*.ass) printf 'header\000event' > "$arg" ;;
	esac
done
`
	if err := os.WriteFile(ffmpeg, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(ffmpeg))

	extension := "ass"
	info := &dao.MediaInfoAggregate{
		Info: dao.MediaInfo{
			SHA:            "0123456789abcdef0123456789abcdef01234567",
			Fonts:          []string{"Arial.ttf"},
			VersionExtract: 0,
		},
		Subtitles: []dao.MediaSubtitle{{
			Index:     0,
			Extension: &extension,
		}},
	}
	sourcePath := filepath.Join(t.TempDir(), "video.mkv")
	if err := os.WriteFile(sourcePath, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}

	metadata := newVideoMetadata(backend)
	if _, err := metadata.extractSubs(context.Background(), sourcePath, info); err != nil {
		t.Fatal(err)
	}

	font := readStoredFile(t, backend, path.Join(info.Info.SHA, "att", "Arial.ttf"))
	if string(font) != "font" {
		t.Fatalf("font = %q", font)
	}
	subtitle := readStoredFile(t, backend, path.Join(info.Info.SHA, "sub", "0.ass"))
	if bytes.IndexByte(subtitle, 0) != -1 || string(subtitle) != "headerevent" {
		t.Fatalf("subtitle = %q", subtitle)
	}
	if info.Info.VersionExtract != 0 {
		t.Fatalf("extract version = %d", info.Info.VersionExtract)
	}
}

func TestVideoMetadataExtractSubsSkipsWithoutSupportedSubtitle(t *testing.T) {
	backend, err := store.NewFileStorageBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := backend.Close(); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("PATH", t.TempDir())

	metadata := newVideoMetadata(backend)
	_, err = metadata.extractSubs(context.Background(), "missing.mkv", &dao.MediaInfoAggregate{
		Info: dao.MediaInfo{
			SHA:   "0123456789abcdef0123456789abcdef01234567",
			Fonts: []string{"Arial.ttf"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readStoredFile(t *testing.T, backend store.StorageBackend, key string) []byte {
	t.Helper()
	file, err := backend.GetItem(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
