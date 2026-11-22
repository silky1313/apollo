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

func (vs *VideoStream) accel() hwAccel {
	if vs.file != nil && vs.file.service != nil && vs.file.service.hwAccel.name != "" {
		return vs.file.service.hwAccel
	}
	return cpuHwAccel("fast")
}

func (vs *VideoStream) getTranscodeArgs(segments string) []string {
	args := []string{
		"-map", fmt.Sprintf("0:V:%d", vs.video.Index),
	}
	if vs.quality == videoOriginal {
		args = append(args, "-c:v", "copy")
		return args
	}

	accel := vs.accel()
	args = append(args, accel.encodeFlags...)
	quality := vs.quality
	if vs.quality != videoTranscode {
		width := int32(float64(vs.quality.height()) / float64(vs.video.Height) * float64(vs.video.Width))
		width = closestMultiple(width, 2)
		if filter := accel.scaleFilter; filter != "" {
			args = append(args, "-vf", fmt.Sprintf(filter, width, vs.quality.height()))
		}
	} else {
		if filter := accel.noResizeFilter; filter != "" {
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
	)
	// forced-idr 让切点是 IDR，-f hls 才能按关键帧切开。没有这个参数的编码器不要传。
	if accel.forceIDR {
		args = append(args, "-forced-idr", "1")
	}
	args = append(args,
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
