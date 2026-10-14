package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/apperr"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 30
)

// VideoHit 是文件名命中的一条视频。Path 与浏览接口一样，是「分类/相对路径」。
type VideoHit struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
}

// SearchVideos 在已配置的分类目录里按文件名子串递归查找。query 不是路径。
func SearchVideos(folders []config.FolderConfig, query string, limit int) ([]VideoHit, error) {
	if query == "" {
		return nil, apperr.ErrInvalidParams
	}
	if filepath.IsAbs(query) {
		return nil, ErrPathForbidden
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	} else if limit > maxSearchLimit {
		limit = maxSearchLimit
	}

	needle := strings.ToLower(query)
	hits := make([]VideoHit, 0)
	for _, folder := range folders {
		if err := searchFolder(folder, needle, limit, &hits); err != nil {
			return nil, err
		}
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

func searchFolder(folder config.FolderConfig, needle string, limit int, hits *[]VideoHit) error {
	walkRoot := filepath.Clean(folder.Path)
	// 配置目录本身若是符号链接，先解析，后面才能判断子项有没有指向外部。
	resolvedRoot, err := filepath.EvalSymlinks(walkRoot)
	if err != nil {
		return err
	}

	return filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if len(*hits) >= limit {
			return fs.SkipAll
		}
		if err != nil {
			if path == walkRoot {
				return err
			}
			return nil
		}
		name := d.Name()
		if path != walkRoot && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !IsVideoFile(name) || !strings.Contains(strings.ToLower(name), needle) {
			return nil
		}

		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !withinRoot(resolvedRoot, resolved) {
			return nil
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(walkRoot, path)
		if err != nil || !withinRoot(walkRoot, path) {
			return nil
		}
		*hits = append(*hits, VideoHit{
			Folder: folder.Name,
			Path:   folder.Name + "/" + filepath.ToSlash(rel),
			Name:   name,
			Size:   info.Size(),
		})
		if len(*hits) >= limit {
			return fs.SkipAll
		}
		return nil
	})
}

func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
