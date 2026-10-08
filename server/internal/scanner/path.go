package scanner

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/silky/apollo/server/internal/config"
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

	return "", "", fmt.Errorf("folder not found: %s", folderName)
}

// WithinDir 把 subPath 拼到 baseDir 下，并拒绝目录穿越。
func WithinDir(baseDir, subPath string) (string, error) {
	if subPath == "" {
		return baseDir, nil
	}

	if strings.Contains(subPath, "..") {
		return "", fmt.Errorf("invalid path: contains '..'")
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
		return "", fmt.Errorf("path traversal detected")
	}

	return fullPath, nil
}
