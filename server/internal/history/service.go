package history

import (
	"context"
	"math"
	"net/http"
	"os"

	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/scanner"
)

// 允许位置略超总时长：不同格式上报的 duration 会有少许误差。
const maxPositionOverrun = 1.05

const listLimit = 500

var ErrPositionOutOfRange = apperr.New(http.StatusBadRequest, "history.position_out_of_range")

// Service 校验片库路径和播放进度后读写播放记录。
type Service struct {
	repo    *Repo
	folders []config.FolderConfig
}

func NewService(repo *Repo, folders []config.FolderConfig) *Service {
	return &Service{repo: repo, folders: folders}
}

func (s *Service) Open(ctx context.Context, userID uint64, path string) (*Record, error) {
	if err := s.checkVideoFile(path); err != nil {
		return nil, err
	}
	return s.repo.Open(ctx, userID, path)
}

func (s *Service) SaveProgress(ctx context.Context, userID uint64, path string, positionSec, durationSec float64, ended bool) error {
	if err := s.checkVideoFile(path); err != nil {
		return err
	}
	position, err := normalizeProgress(positionSec, durationSec, ended)
	if err != nil {
		return err
	}
	return s.repo.SaveProgress(ctx, userID, path, position, durationSec)
}

func (s *Service) Get(ctx context.Context, userID uint64, path string) (*Record, error) {
	return s.repo.Get(ctx, userID, path)
}

func (s *Service) List(ctx context.Context, userID uint64) ([]Record, error) {
	return s.repo.List(ctx, userID, listLimit)
}

// normalizeProgress 假定 durationSec > 0、positionSec >= 0 已由 handler 校验。
func normalizeProgress(positionSec, durationSec float64, ended bool) (float64, error) {
	if positionSec > durationSec*maxPositionOverrun {
		return 0, ErrPositionOutOfRange
	}
	position := math.Min(positionSec, durationSec)
	if ended {
		position = durationSec
	}
	return position, nil
}

// checkVideoFile 要求 path 指向已配置目录下真实存在的视频文件。
func (s *Service) checkVideoFile(path string) error {
	if !scanner.IsVideoFile(path) {
		return scanner.ErrNotVideo
	}
	baseDir, subPath, err := scanner.Resolve(s.folders, path)
	if err != nil {
		return err
	}
	if subPath == "" {
		return scanner.ErrNotVideo
	}
	fullPath, err := scanner.WithinDir(baseDir, subPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		return scanner.ErrFileNotFound
	}
	return nil
}
