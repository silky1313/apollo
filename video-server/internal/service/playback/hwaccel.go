package playback

import "github.com/silky1313/apollo/video-server/internal/config"

// hwAccel 是一份已经展开的 ffmpeg 硬件加速参数。
// 由 newHwAccel 按配置里的后端填好，转码时再拼进命令。
type hwAccel struct {
	// name 是后端名字，如 cpu、videotoolbox，用来确认这份参数已经装好。
	name string
	// decodeFlags 解码参数
	decodeFlags []string
	// encodeFlags 编码参数
	encodeFlags []string
	// scaleFilter 是缩小分辨率时的滤镜，%d:%d 会填成宽和高。
	scaleFilter string
	// noResizeFilter 是同分辨率重编码时的滤镜，只做像素格式转换和上传。CPU 为空。
	noResizeFilter string
	// forceIDR 为真时追加 -forced-idr，让切点是 IDR，分片才能对齐。
	// VideoToolbox 没有这个参数，打开只会在每次转码打出警告。
	forceIDR bool
}

func newHwAccel(cfg config.PlaybackHwAccelConfig) hwAccel {
	preset := cfg.Preset
	if preset == "" {
		preset = "fast"
	}
	switch cfg.Name {
	case "", "cpu", "disabled":
		return cpuHwAccel(preset)
	case "videotoolbox":
		return hwAccel{
			name: "videotoolbox",
			decodeFlags: []string{
				"-init_hw_device", "videotoolbox=vt",
				"-filter_hw_device", "vt",
				"-hwaccel", "videotoolbox",
			},
			// 不设置 -hwaccel_output_format。scale_vt 不能指定输出像素格式，
			// 10-bit 帧留在 GPU 上会编出 10-bit H.264，和播放列表里的 avc1.640028 不一致。
			// 解码帧回到内存后，下面的 format 滤镜把软件帧或回退帧收成 nv12，再上传做 GPU 缩放。
			encodeFlags: []string{
				"-c:v", "h264_videotoolbox",
				// 播放列表对外是 H.264 High。VideoToolbox 的默认 profile 不固定。
				"-profile:v", "high",
			},
			scaleFilter:    "format=nv12|videotoolbox_vld,hwupload,scale_vt=%d:%d",
			noResizeFilter: "format=nv12|videotoolbox_vld,hwupload,scale_vt",
		}
	case "nvenc", "nvidia":
		return hwAccel{
			name: "nvenc",
			decodeFlags: []string{
				"-init_hw_device", "cuda=cu",
				"-filter_hw_device", "cu",
				"-hwaccel", "cuda",
				"-hwaccel_output_format", "cuda",
			},
			encodeFlags: []string{
				"-c:v", "h264_nvenc",
				"-preset", preset,
				"-no-scenecut", "1",
			},
			scaleFilter:    "format=nv12|cuda,hwupload,scale_cuda=%d:%d:format=nv12",
			noResizeFilter: "format=nv12|cuda,hwupload,scale_cuda=format=nv12",
			forceIDR:       true,
		}
	case "vaapi":
		device := cfg.VaapiDevice
		if device == "" {
			device = "/dev/dri/renderD128"
		}
		return hwAccel{
			name: "vaapi",
			decodeFlags: []string{
				"-hwaccel", "vaapi",
				"-vaapi_device", device,
				"-hwaccel_output_format", "vaapi",
			},
			// h264_vaapi 没有 preset，也没有场景检测开关。
			encodeFlags:    []string{"-c:v", "h264_vaapi"},
			scaleFilter:    "format=nv12|vaapi,hwupload,scale_vaapi=%d:%d:format=nv12",
			noResizeFilter: "format=nv12|vaapi,hwupload,scale_vaapi=format=nv12",
			forceIDR:       true,
		}
	case "qsv", "intel":
		device := cfg.QsvDevice
		if device == "" {
			device = "/dev/dri/renderD128"
		}
		return hwAccel{
			name: "qsv",
			decodeFlags: []string{
				"-hwaccel", "qsv",
				"-qsv_device", device,
				"-hwaccel_output_format", "qsv",
			},
			encodeFlags: []string{
				"-c:v", "h264_qsv",
				"-preset", preset,
			},
			scaleFilter:    "format=nv12|qsv,hwupload,scale_qsv=%d:%d:format=nv12",
			noResizeFilter: "format=nv12|qsv,hwupload,scale_qsv=format=nv12",
			forceIDR:       true,
		}
	default:
		return cpuHwAccel(preset)
	}
}

func cpuHwAccel(preset string) hwAccel {
	if preset == "" {
		preset = "fast"
	}
	return hwAccel{
		name: "cpu",
		encodeFlags: []string{
			"-c:v", "libx264",
			"-preset", preset,
			// 关掉场景检测，避免它在 force_key_frames 之外另插关键帧，导致分片切不开。
			"-sc_threshold", "0",
			"-pix_fmt", "yuv420p",
		},
		scaleFilter: "scale=%d:%d",
		forceIDR:    true,
	}
}
