package scanner

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/config"
)

var (
	ErrFolderNotFound = apperr.New(http.StatusNotFound, "media.folder_not_found")
	ErrPathForbidden  = apperr.New(http.StatusForbidden, "media.path_forbidden")
	ErrNotVideo       = apperr.New(http.StatusBadRequest, "media.not_video")
	ErrNotSubtitle    = apperr.New(http.StatusBadRequest, "media.not_subtitle")
	ErrFileNotFound   = apperr.New(http.StatusNotFound, "media.file_not_found")
)

// Resolve 按「分类/相对路径」拆出目录配置。queryPath 为空时返回零值。
func Resolve(folders []config.FolderConfig, queryPath string) (string, string, error) {
	if queryPath == "" {
		return "", "", nil
	}

	parts := strings.SplitN(queryPath, "/", 2)
	folderName := parts[0]
	subPath := ""
	if len(parts) > 1 {
		subPath = parts[1]
	}

	for _, f := range folders {
		if f.Name == folderName {
			return f.Path, subPath, nil
		}
	}

	return "", "", ErrFolderNotFound.With("Folder", folderName)
}

// WithinDir 把 subPath 拼到 baseDir 下，并拒绝目录穿越。
func WithinDir(baseDir, subPath string) (string, error) {
	if subPath == "" {
		return baseDir, nil
	}

	if strings.Contains(subPath, "..") {
		return "", ErrPathForbidden
	}

	fullPath := filepath.Clean(filepath.Join(baseDir, subPath))

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	absFull, err := filepath.Abs(fullPath)
	if err != nil {
		return "", err
	}

	if !strings.HasPrefix(absFull, absBase) {
		return "", ErrPathForbidden
	}

	return fullPath, nil
}
