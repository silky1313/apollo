package playback

import (
	"context"
	"fmt"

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

	NewStream(ctx, file, keyframes, ret, &ret.Stream)
	return ret, nil
}

func (as *AudioStream) getFlags() Flags {
	if as.quality == audioOriginal {
		return AudioF | CopyF
	}
	return AudioF
}

func (as *AudioStream) getOutPath(encoderID int) string {
	return fmt.Sprintf("%s/segment-a%d-%s-%d-%%d.mp4", as.file.out, as.audio.Index, as.quality, encoderID)
}

func (as *AudioStream) getInitPath(encoderID int) string {
	return fmt.Sprintf("%s/init-a%d-%s-%d.mp4", as.file.out, as.audio.Index, as.quality, encoderID)
}

// getTranscodeArgs 只负责音轨映射和编码。切口由 -hls_times 按包时间切开，这里不用 segments。
func (as *AudioStream) getTranscodeArgs(_ string) []string {
	args := []string{
		"-map", fmt.Sprintf("0:a:%d", as.audio.Index),
	}
	if as.quality == audioOriginal {
		args = append(args, "-c:a", "copy")
		return args
	}
	args = append(args,
		// 转码档统一成双声道
		"-ac", "2",
		"-b:a", fmt.Sprint(as.quality.bitrate()),
		"-c:a", "aac",
	)
	return args
}
