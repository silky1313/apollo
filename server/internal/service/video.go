package service

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/dto"
	"github.com/silky1313/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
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

type videoCollectionReader interface {
	List(context.Context) ([]dao.VideoCollection, error)
	GetByName(context.Context, string) (*dao.VideoCollection, error)
}

type VideoService struct {
	videoCollections videoCollectionReader
}

func NewVideoService(videoCollections videoCollectionReader) *VideoService {
	return &VideoService{videoCollections: videoCollections}
}

func (s *VideoService) ListVideoCollections(ctx context.Context) ([]dto.VideoCollectionNameResult, error) {
	videoCollections, err := s.videoCollections.List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.VideoCollectionNameResult, 0, len(videoCollections))
	for i := range videoCollections {
		items = append(items, dto.VideoCollectionNameResult{Name: videoCollections[i].Name})
	}
	return items, nil
}

func (s *VideoService) ListVideos(ctx context.Context, videoCollection, queryPath string) ([]dto.VideoResult, error) {
	baseDir, err := s.videoCollectionDir(ctx, videoCollection)
	if err != nil {
		return nil, err
	}
	if _, err := withinDir(baseDir, queryPath); err != nil {
		return nil, err
	}
	return listFiles(baseDir, queryPath, kindVideo)
}

func (s *VideoService) OpenVideo(ctx context.Context, videoCollection, relPath string) (*dto.OpenedMediaResult, error) {
	fullPath, err := s.videoCollectionFile(ctx, videoCollection, relPath, isVideoFile, ErrNotVideo)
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
	// 判断打开的是否是普通文件
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, ErrFileNotFound
	}
	return &dto.OpenedMediaResult{Reader: file, Path: fullPath, Size: info.Size()}, nil
}

func (s *VideoService) ReadSubtitle(ctx context.Context, videoCollection, relPath string) (*dto.SubtitleResult, error) {
	fullPath, err := s.videoCollectionFile(ctx, videoCollection, relPath, isSubtitleFile, ErrNotSubtitle)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, ErrFileNotFound.Wrap(err)
	}
	return &dto.SubtitleResult{Path: fullPath, Data: data}, nil
}

func (s *VideoService) SearchVideos(ctx context.Context, query string, limit int) ([]dto.VideoSearchResult, error) {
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
	videoCollections, err := s.videoCollections.List(ctx)
	if err != nil {
		return nil, err
	}
	hits := make([]dto.VideoSearchResult, 0)
	for i := range videoCollections {
		found, err := findVideos(videoCollections[i].Path, needle, limit-len(hits))
		if err != nil {
			return nil, err
		}
		for _, hit := range found {
			hits = append(hits, dto.VideoSearchResult{
				VideoCollectionName: videoCollections[i].Name,
				Path:                hit.Path,
				Name:                hit.Name,
				Size:                hit.Size,
			})
		}
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

func (s *VideoService) ValidateVideo(ctx context.Context, videoCollection, relPath string) error {
	fullPath, err := s.videoCollectionFile(ctx, videoCollection, relPath, isVideoFile, ErrNotVideo)
	if err != nil {
		return err
	}
	info, err := os.Stat(fullPath)
	if err != nil || !info.Mode().IsRegular() {
		return ErrFileNotFound
	}
	return nil
}

func (s *VideoService) videoCollectionFile(
	ctx context.Context,
	videoCollection,
	relPath string,
	matches func(string) bool,
	typeErr error,
) (string, error) {
	if !matches(relPath) {
		return "", typeErr
	}
	baseDir, err := s.videoCollectionDir(ctx, videoCollection)
	if err != nil {
		return "", err
	}
	if relPath == "" {
		return "", typeErr
	}
	return withinDir(baseDir, relPath)
}

func (s *VideoService) videoCollectionDir(ctx context.Context, name string) (string, error) {
	if name == "" {
		return "", apperr.ErrInvalidParams
	}
	videoCollection, err := s.videoCollections.GetByName(ctx, name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrFolderNotFound.With("Folder", name)
	}
	if err != nil {
		return "", err
	}
	return videoCollection.Path, nil
}

// 判断 subPath 是否在 baseDir 的子目录下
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

type fileKind int

const (
	kindVideo fileKind = iota
	kindSubtitle
)

type videoHit struct {
	Path string
	Name string
	Size int64
}

func listFiles(baseDir, subPath string, fileType fileKind) ([]dto.VideoResult, error) {
	targetDir := baseDir
	if subPath != "" {
		targetDir = filepath.Join(baseDir, subPath)
	}

	entries, err := os.ReadDir(filepath.Clean(targetDir))
	if err != nil {
		return nil, err
	}

	files := make([]dto.VideoResult, 0)
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}

		relPath := filepath.ToSlash(filepath.Join(subPath, name))
		if entry.IsDir() {
			files = append(files, dto.VideoResult{
				Name:     name + "/",
				Modified: info.ModTime().UTC(),
				Path:     relPath + "/",
				IsDir:    true,
			})
			continue
		}
		if !matchesKind(name, fileType) {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			info, err = os.Stat(filepath.Join(targetDir, name))
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
		}
		files = append(files, dto.VideoResult{
			Name:     name,
			Size:     info.Size(),
			Modified: info.ModTime().UTC(),
			Path:     relPath,
		})
	}
	return files, nil
}

func findVideos(root, needle string, limit int) ([]videoHit, error) {
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	hits := make([]videoHit, 0)
	err = fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if len(hits) >= limit {
			return fs.SkipAll
		}

		name := entry.Name()
		// .隐藏路径跳过
		if entry.IsDir() {
			if path != "." && strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !isVideoFile(name) || !strings.Contains(strings.ToLower(name), needle) {
			return nil
		}

		info, err := videoFileInfo(rootReal, root, path, entry)
		if err != nil {
			return err
		}
		if info == nil {
			return nil
		}
		hits = append(hits, videoHit{
			Path: path,
			Name: name,
			Size: info.Size(),
		})
		return nil
	})
	return hits, err
}

// videoFileInfo 跟随符号链接。目标必须仍在 root 内且是普通文件，否则跳过。
func videoFileInfo(rootReal, root, path string, entry fs.DirEntry) (os.FileInfo, error) {
	info, err := entry.Info()
	if err != nil {
		return nil, err
	}
	// 非符号链接，直接返回
	if info.Mode()&os.ModeSymlink == 0 {
		if !info.Mode().IsRegular() {
			return nil, nil
		}
		return info, nil
	}
	// 转化成真实路径
	target, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil, nil
	}
	// 从rootReal走向target的路径，必须要再rootReal内
	rel, err := filepath.Rel(rootReal, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, nil
	}
	info, err = os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil
	}
	return info, nil
}

func matchesKind(name string, fileType fileKind) bool {
	switch fileType {
	case kindVideo:
		return isVideoFile(name)
	case kindSubtitle:
		return isSubtitleFile(name)
	default:
		return false
	}
}
