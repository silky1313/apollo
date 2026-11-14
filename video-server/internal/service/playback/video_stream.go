package playback

import (
	"context"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/sirupsen/logrus"
)

type VideoStream struct {
	Stream
	video   *dto.MediaVideoResult
	quality videoQuality
}

func (s *PlaybackService) NewVideoStream(ctx context.Context, file *FileStream, idx uint32, quality videoQuality) (*VideoStream, error) {
	ctx = context.WithoutCancel(ctx)
	logrus.WithContext(ctx).WithFields(logrus.Fields{
		"path":    file.Info.SourcePath,
		"idx":     idx,
		"quality": quality,
	}).Info("creating a new video stream")

	keyframes, err := s.getKeyframes(ctx, file, true, idx)
	if err != nil {
		return nil, err
	}

	ret := new(VideoStream)
	ret.quality = quality
	if file.Info != nil {
		for i := range file.Info.Videos {
			if file.Info.Videos[i].Index == idx {
				ret.video = &file.Info.Videos[i]
				break
			}
		}
	}
	if ret.video == nil {
		return nil, apperr.ErrInvalidParams
	}

	NewStream(ctx, file, keyframes, nil, &ret.Stream)
	return ret, nil
}
