package playback

import (
	"context"
	"fmt"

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

	NewStream(ctx, file, keyframes, ret, &ret.Stream)
	return ret, nil
}

func (vs *VideoStream) getFlags() Flags {
	if vs.quality == videoOriginal {
		return VideoF | Transmux
	}
	return VideoF
}

func (vs *VideoStream) getOutPath(encoderID int) string {
	return fmt.Sprintf("%s/segment-%s-%d-%%d.mp4", vs.file.out, vs.quality, encoderID)
}

func (vs *VideoStream) getInitPath(encoderID int) string {
	return fmt.Sprintf("%s/init-%s-%d.mp4", vs.file.out, vs.quality, encoderID)
}

func (vs *VideoStream) getTranscodeArgs(segments string) []string {
	args := []string{
		"-map", fmt.Sprintf("0:V:%d", vs.video.Index),
	}
	if vs.quality == videoOriginal {
		args = append(args, "-c:v", "copy")
		return args
	}

	args = append(args, hardwareEncodeFlags()...)
	quality := vs.quality
	if vs.quality != videoTranscode {
		width := int32(float64(vs.quality.height()) / float64(vs.video.Height) * float64(vs.video.Width))
		width = closestMultiple(width, 2)
		if filter := hardwareScaleFilter(); filter != "" {
			args = append(args, "-vf", fmt.Sprintf(filter, width, vs.quality.height()))
		}
	} else {
		if filter := hardwareNoResizeFilter(); filter != "" {
			args = append(args, "-vf", filter)
		}
		// transcode 没有自己的码率，落到不低于源分辨率的那一档。
		for _, candidate := range videoQualities {
			if candidate.height() >= vs.video.Height {
				quality = candidate
				break
			}
		}
	}
	args = append(args,
		"-bufsize", fmt.Sprint(quality.maxBitrate()*5),
		"-b:v", fmt.Sprint(quality.averageBitrate()),
		"-maxrate", fmt.Sprint(quality.maxBitrate()),
		// 只在转码时生效。forced-idr 让切点是 IDR，-f hls 才能按关键帧切开。
		"-forced-idr", "1",
		"-force_key_frames", segments,
		"-strict", "-2",
	)
	return args
}

func closestMultiple(n int32, x int32) int32 {
	if x > n {
		return x
	}
	n += x / 2
	n -= n % x
	return n
}

// hardwareDecodeFlags、hardwareEncodeFlags 目前固定走 CPU。和 Kyoo 关闭硬件加速时的参数一致。
func hardwareDecodeFlags() []string {
	return nil
}

// 后续增加配置，现在先走默认值，这三个方法应该都是配置的
func hardwareEncodeFlags() []string {
	return []string{
		"-c:v", "libx264",
		"-preset", "fast",
		// 关掉场景检测，避免它在 force_key_frames 之外另插关键帧，导致分片切不开。
		"-sc_threshold", "0",
		"-pix_fmt", "yuv420p",
	}
}

func hardwareScaleFilter() string {
	return "scale=%d:%d"
}

func hardwareNoResizeFilter() string {
	return ""
}
