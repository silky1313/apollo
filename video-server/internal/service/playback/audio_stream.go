package playback

import (
	"context"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/sirupsen/logrus"
)

// AudioStream 是一条音轨在某个档位上的播放流。
type AudioStream struct {
	Stream
	audio   *dto.MediaAudioResult
	quality audioQuality
}

func (s *PlaybackService) NewAudioStream(ctx context.Context, file *FileStream, idx uint32, quality audioQuality) (*AudioStream, error) {
	ctx = context.WithoutCancel(ctx)
	logrus.WithContext(ctx).WithFields(logrus.Fields{
		"path":    file.Info.SourcePath,
		"idx":     idx,
		"quality": quality,
	}).Info("creating a new audio stream")

	keyframes, err := s.getKeyframes(ctx, file, false, idx)
	if err != nil {
		return nil, err
	}

	ret := new(AudioStream)
	ret.quality = quality
	if file.Info != nil {
		for i := range file.Info.Audios {
			if file.Info.Audios[i].Index == idx {
				ret.audio = &file.Info.Audios[i]
				break
			}
		}
	}
	if ret.audio == nil {
		return nil, apperr.ErrInvalidParams
	}

	NewStream(ctx, file, keyframes, nil, &ret.Stream)
	return ret, nil
}
