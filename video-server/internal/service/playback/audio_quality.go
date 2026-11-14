package playback

import "github.com/silky1313/apollo/video-server/internal/dto"

type audioQuality string

const (
	audio128k     audioQuality = "128k"
	audio192k     audioQuality = "192k"
	audio256k     audioQuality = "256k"
	audio320k     audioQuality = "320k"
	audio512k     audioQuality = "512k"
	audioOriginal audioQuality = "original"
)

// ValidAudioQuality 报告路径里的画质名是否是已知音频档。
func ValidAudioQuality(quality string) bool {
	switch audioQuality(quality) {
	case audio128k, audio192k, audio256k, audio320k, audio512k, audioOriginal:
		return true
	default:
		return false
	}
}

var audioQualities = []audioQuality{audio128k, audio192k, audio256k, audio320k, audio512k}

func (q audioQuality) bitrate() uint32 {
	switch q {
	case audio128k:
		return 128_000
	case audio192k:
		return 192_000
	case audio256k:
		return 256_000
	case audio320k:
		return 320_000
	case audio512k:
		return 512_000
	default:
		panic("audio quality has no bitrate: " + string(q))
	}
}

// sourceAudioQuality 把源音频映射到不超过其码率的最高档。码率未知时按 512k。
func sourceAudioQuality(audio dto.MediaAudioResult) audioQuality {
	if audio.Bitrate == 0 {
		return audioQualities[len(audioQualities)-1]
	}
	for _, quality := range audioQualities {
		if quality.bitrate() >= audio.Bitrate {
			return quality
		}
	}
	return audioQualities[len(audioQualities)-1]
}

// matchAudioQuality 按视频档封顶音频档，并且不超过源音频映射档。
func matchAudioQuality(video videoQuality, maxQuality audioQuality) audioQuality {
	var matched audioQuality
	switch video {
	case video240p, video360p, video480p:
		matched = audio128k
	case video720p, video1080p:
		matched = audio192k
	case video1440p:
		matched = audio256k
	case video4k, video8k:
		matched = audio512k
	default:
		return audioOriginal
	}
	if maxQuality != audioOriginal && matched.bitrate() > maxQuality.bitrate() {
		return maxQuality
	}
	return matched
}
