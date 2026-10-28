package service

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type mediaFileType int

const (
	mediaFileVideo mediaFileType = iota
	mediaFileSubtitle
)

type mediaFile struct {
	Name     string
	Size     int64
	Modified time.Time
	Path     string
	IsDir    bool
}

type mediaHit struct {
	Path string
	Name string
	Size int64
}

func listMediaFiles(baseDir, subPath string, fileType mediaFileType) ([]mediaFile, error) {
	targetDir := baseDir
	if subPath != "" {
		targetDir = filepath.Join(baseDir, subPath)
	}

	entries, err := os.ReadDir(filepath.Clean(targetDir))
	if err != nil {
		return nil, err
	}

	files := make([]mediaFile, 0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}

		relPath := name
		if subPath != "" {
			relPath = subPath + "/" + name
		}
		if entry.IsDir() {
			files = append(files, mediaFile{
				Name:     name + "/",
				Modified: info.ModTime().UTC(),
				Path:     relPath + "/",
				IsDir:    true,
			})
			continue
		}
		if !matchesMediaType(name, fileType) {
			continue
		}
		files = append(files, mediaFile{
			Name:     name,
			Size:     info.Size(),
			Modified: info.ModTime().UTC(),
			Path:     relPath,
		})
	}
	return files, nil
}

func searchMediaFiles(root, needle string, limit int) ([]mediaHit, error) {
	walkRoot := filepath.Clean(root)
	resolvedRoot, err := filepath.EvalSymlinks(walkRoot)
	if err != nil {
		return nil, err
	}

	hits := make([]mediaHit, 0)
	err = filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if len(hits) >= limit {
			return fs.SkipAll
		}
		if walkErr != nil {
			if path == walkRoot {
				return walkErr
			}
			return nil
		}

		name := entry.Name()
		if path != walkRoot && strings.HasPrefix(name, ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !isVideoFile(name) || !strings.Contains(strings.ToLower(name), needle) {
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
		hits = append(hits, mediaHit{
			Path: filepath.ToSlash(rel),
			Name: name,
			Size: info.Size(),
		})
		return nil
	})
	return hits, err
}

func matchesMediaType(name string, fileType mediaFileType) bool {
	switch fileType {
	case mediaFileVideo:
		return isVideoFile(name)
	case mediaFileSubtitle:
		return isSubtitleFile(name)
	default:
		return false
	}
}

func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
