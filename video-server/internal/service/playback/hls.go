package playback

import (
	"context"
	"errors"

	"github.com/silky1313/apollo/video-server/internal/dto"
)

func (s *PlaybackService) GetMaster(context.Context, dto.GetMasterParams) (string, error) {
	return "", errors.New("not implemented")
}

func (s *PlaybackService) GetVideoIndex(context.Context, dto.GetVideoIndexParams) (string, error) {
	return "", errors.New("not implemented")
}

func (s *PlaybackService) GetAudioIndex(context.Context, dto.GetAudioIndexParams) (string, error) {
	return "", errors.New("not implemented")
}

func (s *PlaybackService) GetVideoSegment(context.Context, dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	return nil, errors.New("not implemented")
}

func (s *PlaybackService) GetAudioSegment(context.Context, dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	return nil, errors.New("not implemented")
}
