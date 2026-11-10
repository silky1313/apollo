package store

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFileStorageBackend(t *testing.T) {
	ctx := context.Background()
	backend := newTestFileStorageBackend(t)

	if err := backend.SaveItem(ctx, "sha/sub/0.ass", strings.NewReader("subtitle")); err != nil {
		t.Fatal(err)
	}
	if err := backend.SaveItemWithCallback(
		ctx,
		"sha/att/font.ttf",
		func(_ context.Context, writer io.Writer) error {
			_, err := io.WriteString(writer, "font")
			return err
		},
	); err != nil {
		t.Fatal(err)
	}

	exists, err := backend.DoesItemExist(ctx, "sha/sub/0.ass")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("saved item does not exist")
	}

	items, err := backend.ListItemsWithPrefix(ctx, "sha/")
	if err != nil {
		t.Fatal(err)
	}
	wantItems := []string{"sha/att/font.ttf", "sha/sub/0.ass"}
	if !reflect.DeepEqual(items, wantItems) {
		t.Fatalf("items = %v, want %v", items, wantItems)
	}
	if got := readItem(t, backend, "sha/sub/0.ass"); got != "subtitle" {
		t.Fatalf("contents = %q, want %q", got, "subtitle")
	}

	if err := backend.DeleteItem(ctx, "sha/sub/0.ass"); err != nil {
		t.Fatal(err)
	}
	if err := backend.DeleteItem(ctx, "sha/sub/0.ass"); err != nil {
		t.Fatal(err)
	}
	if err := backend.DeleteItemsWithPrefix(ctx, "sha/"); err != nil {
		t.Fatal(err)
	}
	items, err = backend.ListItemsWithPrefix(ctx, "sha/")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("items after deletion = %v, want none", items)
	}
}

func TestFileStorageBackendRejectsInvalidPaths(t *testing.T) {
	ctx := context.Background()
	backend := newTestFileStorageBackend(t)

	for _, itemPath := range []string{"", "/absolute", "../outside", "sha/../outside", "sha//file", `sha\file`} {
		if err := backend.SaveItem(ctx, itemPath, strings.NewReader("data")); err == nil {
			t.Errorf("SaveItem(%q) succeeded, want error", itemPath)
		}
	}
	if _, err := backend.ListItemsWithPrefix(ctx, "../"); err == nil {
		t.Fatal("ListItemsWithPrefix accepted path traversal")
	}
}

func TestSaveFilesToBackend(t *testing.T) {
	ctx := context.Background()
	backend := newTestFileStorageBackend(t)

	source := t.TempDir()
	writeTestFile(t, filepath.Join(source, "sub", "0.ass"), "subtitle")
	writeTestFile(t, filepath.Join(source, "att", "font.ttf"), "font")
	if err := SaveFilesToBackend(ctx, backend, source, "sha"); err != nil {
		t.Fatal(err)
	}

	items, err := backend.ListItemsWithPrefix(ctx, "sha/")
	if err != nil {
		t.Fatal(err)
	}
	wantItems := []string{"sha/att/font.ttf", "sha/sub/0.ass"}
	if !reflect.DeepEqual(items, wantItems) {
		t.Fatalf("items = %v, want %v", items, wantItems)
	}
}

func newTestFileStorageBackend(t *testing.T) *FileStorageBackend {
	t.Helper()
	backend, err := NewFileStorageBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := backend.Close(); err != nil {
			t.Error(err)
		}
	})
	return backend
}

func readItem(t *testing.T, backend StorageBackend, itemPath string) string {
	t.Helper()
	item, err := backend.GetItem(context.Background(), itemPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := item.Close(); err != nil {
			t.Error(err)
		}
	}()
	contents, err := io.ReadAll(item)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func writeTestFile(t *testing.T, filePath, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filePath), 0o770); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte(contents), 0o660); err != nil {
		t.Fatal(err)
	}
}
