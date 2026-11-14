package playback

import "github.com/silky1313/apollo/video-server/internal/dto"

type videoQuality string

const (
	video240p      videoQuality = "240p"
	video360p      videoQuality = "360p"
	video480p      videoQuality = "480p"
	video720p      videoQuality = "720p"
	video1080p     videoQuality = "1080p"
	video1440p     videoQuality = "1440p"
	video4k        videoQuality = "4k"
	video8k        videoQuality = "8k"
	videoTranscode videoQuality = "transcode"
	videoOriginal  videoQuality = "original"
)

// ValidVideoQuality 报告路径里的画质名是否是已知视频档。
func ValidVideoQuality(quality string) bool {
	switch videoQuality(quality) {
	case video240p, video360p, video480p, video720p, video1080p, video1440p, video4k, video8k, videoTranscode, videoOriginal:
		return true
	default:
		return false
	}
}

// videoQualities 不含 original 和 transcode，这两档按源片单独处理。
var videoQualities = []videoQuality{
	video240p,
	video360p,
	video480p,
	video720p,
	video1080p,
	video1440p,
	video4k,
	video8k,
}

func (q videoQuality) averageBitrate() uint32 {
	switch q {
	case video240p:
		return 400_000
	case video360p:
		return 800_000
	case video480p:
		return 1_200_000
	case video720p:
		return 2_400_000
	case video1080p:
		return 4_800_000
	case video1440p:
		return 9_600_000
	case video4k:
		return 16_000_000
	case video8k:
		return 28_000_000
	default:
		panic("video quality has no average bitrate: " + string(q))
	}
}

func (q videoQuality) maxBitrate() uint32 {
	switch q {
	case video240p:
		return 700_000
	case video360p:
		return 1_400_000
	case video480p:
		return 2_100_000
	case video720p:
		return 4_000_000
	case video1080p:
		return 8_000_000
	case video1440p:
		return 12_000_000
	case video4k:
		return 28_000_000
	case video8k:
		return 40_000_000
	default:
		panic("video quality has no max bitrate: " + string(q))
	}
}

func (q videoQuality) height() uint32 {
	switch q {
	case video240p:
		return 240
	case video360p:
		return 360
	case video480p:
		return 480
	case video720p:
		return 720
	case video1080p:
		return 1080
	case video1440p:
		return 1440
	case video4k:
		return 2160
	case video8k:
		return 4320
	default:
		panic("video quality has no height: " + string(q))
	}
}

// sourceVideoQuality 把源视频映射到阶梯档，用来估算 original 和 transcode 的码率。
func sourceVideoQuality(video dto.MediaVideoResult) videoQuality {
	for _, quality := range videoQualities {
		if quality.height() >= video.Height || quality.averageBitrate() >= video.Bitrate {
			return quality
		}
	}
	return video240p
}
