package service

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/http/apperr"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 30
)

var (
	ErrFolderNotFound = apperr.New(http.StatusNotFound, "media.folder_not_found")
	ErrPathForbidden  = apperr.New(http.StatusForbidden, "media.path_forbidden")
	ErrNotVideo       = apperr.New(http.StatusBadRequest, "media.not_video")
	ErrNotSubtitle    = apperr.New(http.StatusBadRequest, "media.not_subtitle")
	ErrFileNotFound   = apperr.New(http.StatusNotFound, "media.file_not_found")
)

type FileInfo struct {
	Name         string    `json:"name"`
	Size         int64     `json:"size"`
	Modified     time.Time `json:"modified"`
	Path         string    `json:"path"`
	IsDir        bool      `json:"isDir"`
	IsCollection bool      `json:"isCollection,omitempty"`
}

type VideoHit struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
}

type OpenedMedia struct {
	Reader io.ReadSeekCloser
	Path   string
	Size   int64
}

type Subtitle struct {
	Path string
	Data []byte
}

type MediaService struct {
	folders []config.FolderConfig
}

func NewMediaService(folders []config.FolderConfig) *MediaService {
	return &MediaService{folders: folders}
}

func (s *MediaService) ListVideos(queryPath string) ([]FileInfo, error) {
	if queryPath == "" {
		items := make([]FileInfo, 0, len(s.folders))
		for _, folder := range s.folders {
			items = append(items, FileInfo{
				Name:         folder.Name,
				Path:         folder.Name,
				IsDir:        true,
				IsCollection: true,
			})
		}
		return items, nil
	}

	folderName, baseDir, subPath, err := s.resolve(queryPath)
	if err != nil {
		return nil, err
	}
	if _, err := withinDir(baseDir, subPath); err != nil {
		return nil, err
	}
	files, err := listMediaFiles(baseDir, subPath, mediaFileVideo)
	if err != nil {
		return nil, err
	}

	items := make([]FileInfo, 0, len(files))
	for _, file := range files {
		items = append(items, FileInfo{
			Name:     file.Name,
			Size:     file.Size,
			Modified: file.Modified,
			Path:     folderName + "/" + file.Path,
			IsDir:    file.IsDir,
		})
	}
	return items, nil
}

func (s *MediaService) OpenVideo(path string) (*OpenedMedia, error) {
	fullPath, err := s.resolveFile(path, isVideoFile, ErrNotVideo)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(fullPath)
	if err != nil {
		return nil, ErrFileNotFound.Wrap(err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, ErrFileNotFound
	}
	return &OpenedMedia{Reader: file, Path: fullPath, Size: info.Size()}, nil
}

func (s *MediaService) ReadSubtitle(path string) (*Subtitle, error) {
	fullPath, err := s.resolveFile(path, isSubtitleFile, ErrNotSubtitle)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, ErrFileNotFound.Wrap(err)
	}
	return &Subtitle{Path: fullPath, Data: data}, nil
}

func (s *MediaService) SearchVideos(query string, limit int) ([]VideoHit, error) {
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
	for _, folder := range s.folders {
		found, err := searchMediaFiles(folder.Path, needle, limit-len(hits))
		if err != nil {
			return nil, err
		}
		for _, hit := range found {
			hits = append(hits, VideoHit{
				Folder: folder.Name,
				Path:   folder.Name + "/" + hit.Path,
				Name:   hit.Name,
				Size:   hit.Size,
			})
		}
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

func (s *MediaService) ValidateVideo(path string) error {
	fullPath, err := s.resolveFile(path, isVideoFile, ErrNotVideo)
	if err != nil {
		return err
	}
	info, err := os.Stat(fullPath)
	if err != nil || !info.Mode().IsRegular() {
		return ErrFileNotFound
	}
	return nil
}

func (s *MediaService) resolveFile(path string, matches func(string) bool, typeErr error) (string, error) {
	if !matches(path) {
		return "", typeErr
	}
	_, baseDir, subPath, err := s.resolve(path)
	if err != nil {
		return "", err
	}
	if subPath == "" {
		return "", typeErr
	}
	return withinDir(baseDir, subPath)
}

func (s *MediaService) resolve(queryPath string) (string, string, string, error) {
	parts := strings.SplitN(queryPath, "/", 2)
	folderName := parts[0]
	subPath := ""
	if len(parts) > 1 {
		subPath = parts[1]
	}
	for _, folder := range s.folders {
		if folder.Name == folderName {
			return folderName, folder.Path, subPath, nil
		}
	}
	return "", "", "", ErrFolderNotFound.With("Folder", folderName)
}

func withinDir(baseDir, subPath string) (string, error) {
	if subPath == "" {
		return baseDir, nil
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
	rel, err := filepath.Rel(absBase, absFull)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrPathForbidden
	}
	return fullPath, nil
}

func isVideoFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mkv", ".avi", ".webm", ".flv", ".mov":
		return true
	default:
		return false
	}
}

func isSubtitleFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".srt", ".ass", ".vtt":
		return true
	default:
		return false
	}
}
