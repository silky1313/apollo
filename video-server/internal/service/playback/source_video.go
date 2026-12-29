package playback

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"html"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrInvalidSourcePath = errors.New("invalid source path")
	ErrSourceForbidden   = errors.New("source path escapes collection")
	ErrSourceNotFound    = errors.New("source file not found")
	ErrSourceNotVideo    = errors.New("source file is not a supported video")
)

type videoSource struct {
	Path         string    // 绝对路径
	RelativePath string    // 相对路径
	Size         int64     // 文件大小
	ModifiedAt   time.Time // 修改时间
	SHA          string    // sha值
}

type resolvedPath struct {
	Path         string      // 绝对路径
	RelativePath string      // 相对路径
	Info         os.FileInfo // 文件信息
}

func resolveVideoSource(collectionRoot, relativePath string) (*videoSource, error) {
	relativePath, err := normalizeRelativePath(relativePath)
	if err != nil || relativePath == "" {
		return nil, ErrInvalidSourcePath
	}
	if !isVideoPath(relativePath) {
		return nil, ErrSourceNotVideo
	}
	resolved, err := resolvePath(collectionRoot, relativePath)
	// 兼容被 HTML 转义的旧播放链接，同时优先使用真实文件名。
	if errors.Is(err, ErrSourceNotFound) {
		unescapedPath := html.UnescapeString(relativePath)
		if unescapedPath != relativePath {
			unescapedPath, err = normalizeRelativePath(unescapedPath)
			if err != nil || unescapedPath == "" {
				return nil, ErrInvalidSourcePath
			}
			if !isVideoPath(unescapedPath) {
				return nil, ErrSourceNotVideo
			}
			resolved, err = resolvePath(collectionRoot, unescapedPath)
		}
	}
	if err != nil {
		return nil, err
	}
	if !resolved.Info.Mode().IsRegular() {
		return nil, ErrSourceNotFound
	}
	return &videoSource{
		Path:         resolved.Path,
		RelativePath: resolved.RelativePath,
		Size:         resolved.Info.Size(),
		ModifiedAt:   resolved.Info.ModTime(),
		SHA:          sourceSHA(resolved.Path, resolved.Info.ModTime()),
	}, nil
}

func resolvePath(collectionRoot, relativePath string) (*resolvedPath, error) {
	root, err := filepath.EvalSymlinks(filepath.Clean(collectionRoot))
	if err != nil {
		return nil, ErrSourceNotFound
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	// FromSlash替换 / 为当前操作系统里的路径分隔符
	target := filepath.Join(root, filepath.FromSlash(relativePath))
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return nil, ErrSourceNotFound
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	inside, err := filepath.Rel(root, target)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return nil, ErrSourceForbidden
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, ErrSourceNotFound
	}
	return &resolvedPath{
		Path:         target,
		RelativePath: relativePath,
		Info:         info,
	}, nil
}

func normalizeRelativePath(relativePath string) (string, error) {
	relativePath = strings.ReplaceAll(relativePath, "\\", "/")
	if path.IsAbs(relativePath) || filepath.IsAbs(relativePath) {
		return "", ErrInvalidSourcePath
	}
	relativePath = path.Clean(relativePath)
	if relativePath == "." {
		return "", nil
	}
	if relativePath == ".." || strings.HasPrefix(relativePath, "../") {
		return "", ErrInvalidSourcePath
	}
	return relativePath, nil
}

func sourceSHA(realPath string, modifiedAt time.Time) string {
	hash := sha1.New()
	_, _ = hash.Write([]byte(realPath))
	_, _ = hash.Write([]byte(modifiedAt.String()))
	return hex.EncodeToString(hash.Sum(nil))
}

func isVideoPath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".mkv", ".avi", ".webm", ".flv", ".mov":
		return true
	default:
		return false
	}
}
