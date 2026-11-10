package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type FileStorageBackend struct {
	baseDirectory string
	root          *os.Root
}

var _ StorageBackend = (*FileStorageBackend)(nil)

func NewFileStorageBackend(baseDirectory string) (*FileStorageBackend, error) {
	absolute, err := filepath.Abs(filepath.Clean(baseDirectory))
	if err != nil {
		return nil, fmt.Errorf("resolve storage directory: %w", err)
	}
	if err := os.MkdirAll(absolute, 0o770); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, fmt.Errorf("open storage directory: %w", err)
	}
	return &FileStorageBackend{baseDirectory: absolute, root: root}, nil
}

func (s *FileStorageBackend) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}

func (s *FileStorageBackend) DoesItemExist(ctx context.Context, itemPath string) (bool, error) {
	itemPath, err := validItemPath(itemPath)
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	_, err = s.root.Stat(filepath.FromSlash(itemPath))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("stat item %q: %w", itemPath, err)
	}
}

func (s *FileStorageBackend) ListItemsWithPrefix(
	ctx context.Context,
	pathPrefix string,
) ([]string, error) {
	pathPrefix, err := validPathPrefix(pathPrefix)
	if err != nil {
		return nil, err
	}
	items := make([]string, 0)
	err = fs.WalkDir(s.root.FS(), ".", func(itemPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		itemPath = strings.TrimPrefix(filepath.ToSlash(itemPath), "./")
		if strings.HasPrefix(itemPath, pathPrefix) {
			items = append(items, itemPath)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list items with prefix %q: %w", pathPrefix, err)
	}
	sort.Strings(items)
	return items, nil
}

func (s *FileStorageBackend) DeleteItem(ctx context.Context, itemPath string) error {
	itemPath, err := validItemPath(itemPath)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err = s.root.Remove(filepath.FromSlash(itemPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete item %q: %w", itemPath, err)
	}
	return nil
}

func (s *FileStorageBackend) DeleteItemsWithPrefix(
	ctx context.Context,
	pathPrefix string,
) error {
	items, err := s.ListItemsWithPrefix(ctx, pathPrefix)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := s.DeleteItem(ctx, item); err != nil {
			return err
		}
	}
	return nil
}

func (s *FileStorageBackend) SaveItemWithCallback(
	ctx context.Context,
	itemPath string,
	writeContents ContentsWriterCallback,
) (err error) {
	itemPath, err = validItemPath(itemPath)
	if err != nil {
		return err
	}
	if writeContents == nil {
		return errors.New("write contents callback is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.mkdirAll(path.Dir(itemPath), 0o770); err != nil {
		return err
	}
	tempName, err := randomName(".tmp-")
	if err != nil {
		return err
	}
	tempPath := path.Join(path.Dir(itemPath), tempName)
	file, err := s.root.OpenFile(
		filepath.FromSlash(tempPath),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0o660,
	)
	if err != nil {
		return fmt.Errorf("create temporary item %q: %w", tempPath, err)
	}
	closed := false
	defer func() {
		if !closed {
			closeErr := file.Close()
			if err == nil {
				err = closeErr
			}
		}
		_ = s.root.Remove(filepath.FromSlash(tempPath))
	}()
	if err := writeContents(ctx, file); err != nil {
		return fmt.Errorf("write item %q: %w", itemPath, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync item %q: %w", itemPath, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close item %q: %w", itemPath, err)
	}
	closed = true
	if err := os.Rename(
		filepath.Join(s.baseDirectory, filepath.FromSlash(tempPath)),
		filepath.Join(s.baseDirectory, filepath.FromSlash(itemPath)),
	); err != nil {
		return fmt.Errorf("commit item %q: %w", itemPath, err)
	}
	return nil
}

func (s *FileStorageBackend) SaveItem(
	ctx context.Context,
	itemPath string,
	contents io.Reader,
) error {
	if contents == nil {
		return errors.New("item contents are nil")
	}
	return s.SaveItemWithCallback(ctx, itemPath, func(_ context.Context, writer io.Writer) error {
		_, err := io.Copy(writer, contents)
		return err
	})
}

func (s *FileStorageBackend) GetItem(
	ctx context.Context,
	itemPath string,
) (io.ReadCloser, error) {
	itemPath, err := validItemPath(itemPath)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := s.root.Open(filepath.FromSlash(itemPath))
	if err != nil {
		return nil, fmt.Errorf("open item %q: %w", itemPath, err)
	}
	return file, nil
}

func (s *FileStorageBackend) mkdirAll(itemPath string, mode fs.FileMode) error {
	if itemPath == "." {
		return nil
	}
	current := ""
	for _, part := range strings.Split(itemPath, "/") {
		current = path.Join(current, part)
		err := s.root.Mkdir(filepath.FromSlash(current), mode)
		if err == nil {
			continue
		}
		if !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("create storage directory %q: %w", current, err)
		}
		info, statErr := s.root.Stat(filepath.FromSlash(current))
		if statErr != nil {
			return statErr
		}
		if !info.IsDir() {
			return &fs.PathError{Op: "mkdir", Path: current, Err: fs.ErrExist}
		}
	}
	return nil
}

func validItemPath(itemPath string) (string, error) {
	if itemPath == "" ||
		strings.Contains(itemPath, "\\") ||
		strings.HasPrefix(itemPath, "/") {
		return "", fmt.Errorf("invalid storage item path %q", itemPath)
	}
	for _, part := range strings.Split(itemPath, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("invalid storage item path %q", itemPath)
		}
	}
	if path.Clean(itemPath) != itemPath {
		return "", fmt.Errorf("invalid storage item path %q", itemPath)
	}
	return itemPath, nil
}

func validPathPrefix(pathPrefix string) (string, error) {
	if pathPrefix == "" {
		return "", nil
	}
	if strings.Contains(pathPrefix, "\\") || strings.HasPrefix(pathPrefix, "/") {
		return "", fmt.Errorf("invalid storage path prefix %q", pathPrefix)
	}
	trimmed := strings.TrimSuffix(pathPrefix, "/")
	for _, part := range strings.Split(trimmed, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("invalid storage path prefix %q", pathPrefix)
		}
	}
	return pathPrefix, nil
}

func randomName(prefix string) (string, error) {
	var data [12]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(data[:]), nil
}
