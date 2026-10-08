package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	videoExts    = newExtSet(".mp4", ".mkv", ".avi", ".webm", ".flv", ".mov")
	subtitleExts = newExtSet(".srt", ".ass", ".vtt")
)

type FileInfo struct {
	Name         string    `json:"name"`
	Size         int64     `json:"size"`
	Modified     time.Time `json:"modified"`
	Path         string    `json:"path"`
	IsDir        bool      `json:"isDir"`
	IsCollection bool      `json:"isCollection,omitempty"`
}

type FileType int

const (
	FileTypeVideo FileType = iota
	FileTypeSubtitle
)

func newExtSet(exts ...string) map[string]bool {
	m := make(map[string]bool, len(exts))
	for _, ext := range exts {
		m[ext] = true
	}
	return m
}

func isMatchExt(name string, exts map[string]bool) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return exts[ext]
}

func ScanDir(baseDir, subPath string, fileType FileType) ([]FileInfo, error) {
	targetDir := baseDir
	if subPath != "" {
		targetDir = filepath.Join(baseDir, subPath)
	}

	targetDir = filepath.Clean(targetDir)

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return nil, err
	}

	var extFilter map[string]bool
	switch fileType {
	case FileTypeVideo:
		extFilter = videoExts
	case FileTypeSubtitle:
		extFilter = subtitleExts
	}

	files := make([]FileInfo, 0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}

		if entry.IsDir() {
			relPath := name + "/"
			if subPath != "" {
				relPath = subPath + "/" + name + "/"
			}
			files = append(files, FileInfo{
				Name:     name + "/",
				Size:     0,
				Modified: info.ModTime().UTC(),
				Path:     relPath,
				IsDir:    true,
			})
			continue
		}

		if extFilter != nil && !isMatchExt(name, extFilter) {
			continue
		}

		relPath := name
		if subPath != "" {
			relPath = subPath + "/" + name
		}
		files = append(files, FileInfo{
			Name:     name,
			Size:     info.Size(),
			Modified: info.ModTime().UTC(),
			Path:     relPath,
			IsDir:    false,
		})
	}

	return files, nil
}

// ListSubtitles returns subtitle files in the same directory as the given file.
func ListSubtitles(baseDir, filePath string) ([]FileInfo, error) {
	dir := filepath.Dir(filePath)
	return ScanDir(baseDir, dir, FileTypeSubtitle)
}

// IsVideoFile checks if a filename has a video extension.
func IsVideoFile(name string) bool {
	return isMatchExt(name, videoExts)
}

// IsSubtitleFile checks if a filename has a subtitle extension.
func IsSubtitleFile(name string) bool {
	return isMatchExt(name, subtitleExts)
}
