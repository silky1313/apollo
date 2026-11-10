package store

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

type ContentsWriterCallback func(context.Context, io.Writer) error

// StorageBackend stores derived media items by logical path.
type StorageBackend interface {
	DoesItemExist(context.Context, string) (bool, error)
	ListItemsWithPrefix(context.Context, string) ([]string, error)
	DeleteItem(context.Context, string) error
	DeleteItemsWithPrefix(context.Context, string) error
	SaveItemWithCallback(context.Context, string, ContentsWriterCallback) error
	SaveItem(context.Context, string, io.Reader) error
	GetItem(context.Context, string) (io.ReadCloser, error)
	Close() error
}

func SaveFilesToBackend(
	ctx context.Context,
	backend StorageBackend,
	source,
	destination string,
) error {
	err := filepath.WalkDir(source, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(source, filePath)
		if err != nil {
			return err
		}
		key := path.Join(destination, filepath.ToSlash(relative))
		file, err := os.Open(filePath)
		if err != nil {
			return err
		}
		saveErr := backend.SaveItem(ctx, key, file)
		closeErr := file.Close()
		if saveErr != nil {
			return fmt.Errorf("save file %q as %q: %w", filePath, key, saveErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close file %q: %w", filePath, closeErr)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk files in %q: %w", source, err)
	}
	return nil
}
