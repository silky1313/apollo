package playback

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
)

func TestNewStreamGrowsSegments(t *testing.T) {
	kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
	kf.Info.Ready.Add(1)
	kf.Add([]float64{0, 4, 8})
	kf.Info.Ready.Done()

	stream := &Stream{}
	NewStream(context.Background(), &FileStream{}, kf, nil, stream)
	stream.ready.Wait()
	if len(stream.segments) != 3 {
		t.Fatalf("segments = %d", len(stream.segments))
	}
	for i, seg := range stream.segments {
		if seg.channel == nil {
			t.Fatalf("segment %d channel is nil", i)
		}
	}

	kf.Add([]float64{12, 16})
	if len(stream.segments) != 5 || stream.segments[4].channel == nil {
		t.Fatalf("segments = %d", len(stream.segments))
	}
}

func TestVideoStreamGetIndex(t *testing.T) {
	t.Run("in progress", func(t *testing.T) {
		kf := &dto.Keyframe{Info: &dto.KeyframeInfo{}}
		kf.Info.Ready.Add(1)
		kf.Add([]float64{0, 4, 8, 12})
		stream := &VideoStream{Stream: Stream{
			keyframes: kf,
			file:      &FileStream{Info: &dto.MediaInfoResult{Duration: 20}},
		}}
		got, err := stream.GetIndex(context.Background(), "q")
		if err != nil {
			t.Fatal(err)
		}
		want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:4
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4?q"
#EXTINF:4.000000
segment-0.mp4?q
#EXTINF:4.000000
segment-1.mp4?q
`
		if got != want {
			t.Fatalf("playlist =\n%s\nwant =\n%s", got, want)
		}
	})

	t.Run("done", func(t *testing.T) {
		stream := &VideoStream{Stream: Stream{
			keyframes: &dto.Keyframe{
				Keyframes: []float64{0, 4, 8},
				IsDone:    true,
				Info:      &dto.KeyframeInfo{},
			},
			file: &FileStream{Info: &dto.MediaInfoResult{Duration: 20}},
		}}
		got, err := stream.GetIndex(context.Background(), "q")
		if err != nil {
			t.Fatal(err)
		}
		want := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:4
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4?q"
#EXTINF:4.000000
segment-0.mp4?q
#EXTINF:4.000000
segment-1.mp4?q
#EXTINF:12.000000
segment-2.mp4?q
#EXT-X-ENDLIST`
		if got != want {
			t.Fatalf("playlist =\n%s\nwant =\n%s", got, want)
		}
	})
}

func TestKeyframeSlice(t *testing.T) {
	done := &dto.Keyframe{
		Keyframes: []float64{0, 1, 2, 3},
		IsDone:    true,
		Info:      &dto.KeyframeInfo{},
	}
	if got := done.Slice(1, 3); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("slice = %v", got)
	}
	if got := done.Slice(3, 1); len(got) != 0 {
		t.Fatalf("empty slice = %v", got)
	}

	running := &dto.Keyframe{
		Keyframes: []float64{0, 1, 2},
		Info:      &dto.KeyframeInfo{},
	}
	got := running.Slice(0, 3)
	running.Add([]float64{4})
	if len(got) != 3 || got[2] != 2 {
		t.Fatalf("copied slice = %v", got)
	}
}

func TestVideoTranscodeArgs(t *testing.T) {
	vs := &VideoStream{
		video:   &dto.MediaVideoResult{Index: 2, Width: 640, Height: 360},
		quality: videoOriginal,
	}
	if got := strings.Join(vs.getTranscodeArgs("1,2"), " "); got != "-map 0:V:2 -c:v copy" {
		t.Fatalf("original args = %s", got)
	}

	vs.quality = video240p
	got := strings.Join(vs.getTranscodeArgs("0.000000,2.000000"), " ")
	for _, part := range []string{
		"-map 0:V:2",
		"-c:v libx264",
		"-preset fast",
		"-sc_threshold 0",
		"-pix_fmt yuv420p",
		"-vf scale=426:240",
		"-bufsize 3500000",
		"-b:v 400000",
		"-maxrate 700000",
		"-forced-idr 1",
		"-force_key_frames 0.000000,2.000000",
	} {
		if !strings.Contains(got, part) {
			t.Fatalf("240p args missing %q\n%s", part, got)
		}
	}

	vs.quality = videoTranscode
	got = strings.Join(vs.getTranscodeArgs("4"), " ")
	if strings.Contains(got, "-vf ") {
		t.Fatalf("transcode should not scale\n%s", got)
	}
	for _, part := range []string{"-b:v 800000", "-maxrate 1400000", "-bufsize 7000000", "-force_key_frames 4"} {
		if !strings.Contains(got, part) {
			t.Fatalf("transcode args missing %q\n%s", part, got)
		}
	}
}

func TestVideoTranscodeArgsHardware(t *testing.T) {
	video := &dto.MediaVideoResult{Index: 0, Width: 1920, Height: 1080}
	cases := []struct {
		name    string
		cfg     config.PlaybackHwAccelConfig
		present []string
		absent  []string
	}{
		{
			name: "videotoolbox",
			cfg:  config.PlaybackHwAccelConfig{Name: "videotoolbox"},
			present: []string{
				"-c:v h264_videotoolbox",
				"-profile:v high",
				"-vf format=nv12|videotoolbox_vld,hwupload,scale_vt=1280:720",
			},
			absent: []string{"-preset", "-forced-idr", "libx264"},
		},
		{
			name: "nvenc",
			cfg:  config.PlaybackHwAccelConfig{Name: "nvidia", Preset: "medium"},
			present: []string{
				"-c:v h264_nvenc",
				"-preset medium",
				"-no-scenecut 1",
				"-vf format=nv12|cuda,hwupload,scale_cuda=1280:720:format=nv12",
				"-forced-idr 1",
			},
		},
		{
			name: "vaapi",
			cfg:  config.PlaybackHwAccelConfig{Name: "vaapi", VaapiDevice: "/dev/dri/renderD129"},
			present: []string{
				"-c:v h264_vaapi",
				"-vf format=nv12|vaapi,hwupload,scale_vaapi=1280:720:format=nv12",
			},
			absent: []string{"-preset"},
		},
		{
			name: "qsv",
			cfg:  config.PlaybackHwAccelConfig{Name: "intel", Preset: "faster", QsvDevice: "/dev/dri/renderD129"},
			present: []string{
				"-c:v h264_qsv",
				"-preset faster",
				"-vf format=nv12|qsv,hwupload,scale_qsv=1280:720:format=nv12",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			accel := newHwAccel(tc.cfg)
			vs := &VideoStream{
				Stream:  Stream{file: &FileStream{service: &PlaybackService{hwAccel: accel}}},
				video:   video,
				quality: video720p,
			}
			got := strings.Join(vs.getTranscodeArgs("1"), " ")
			for _, part := range tc.present {
				if !strings.Contains(got, part) {
					t.Fatalf("missing %q\n%s", part, got)
				}
			}
			for _, part := range tc.absent {
				if strings.Contains(got, part) {
					t.Fatalf("unexpected %q\n%s", part, got)
				}
			}

			vs.quality = videoTranscode
			got = strings.Join(vs.getTranscodeArgs("1"), " ")
			if accel.noResizeFilter == "" {
				if strings.Contains(got, "-vf ") {
					t.Fatalf("transcode should not scale\n%s", got)
				}
				return
			}
			if !strings.Contains(got, "-vf "+accel.noResizeFilter) {
				t.Fatalf("transcode filter = %s", got)
			}
		})
	}
}

func TestDecodeFlags(t *testing.T) {
	accel := newHwAccel(config.PlaybackHwAccelConfig{Name: "videotoolbox"})
	stream := &Stream{file: &FileStream{service: &PlaybackService{hwAccel: accel}}}
	got := strings.Join(stream.decodeFlags(), " ")
	for _, part := range []string{"-init_hw_device videotoolbox=vt", "-filter_hw_device vt", "-hwaccel videotoolbox"} {
		if !strings.Contains(got, part) {
			t.Fatalf("decode flags missing %q\n%s", part, got)
		}
	}
	if strings.Contains(got, "hwaccel_output_format") {
		t.Fatalf("videotoolbox should download frames before the format filter\n%s", got)
	}

	vaapi := newHwAccel(config.PlaybackHwAccelConfig{Name: "vaapi", VaapiDevice: "/dev/dri/renderD129"})
	if !strings.Contains(strings.Join(vaapi.decodeFlags, " "), "-vaapi_device /dev/dri/renderD129") {
		t.Fatalf("vaapi device = %v", vaapi.decodeFlags)
	}
	qsv := newHwAccel(config.PlaybackHwAccelConfig{Name: "qsv", QsvDevice: "/dev/dri/renderD130"})
	if !strings.Contains(strings.Join(qsv.decodeFlags, " "), "-qsv_device /dev/dri/renderD130") {
		t.Fatalf("qsv device = %v", qsv.decodeFlags)
	}
}

func TestSegmentRequestError(t *testing.T) {
	if !errors.Is(segmentRequestError(ErrSegmentOutOfRange), apperr.ErrPlaybackSegmentNotFound) {
		t.Fatal("out of range was not mapped")
	}
	if !errors.Is(segmentRequestError(errSegmentTimeout), apperr.ErrTimeout) {
		t.Fatal("timeout was not mapped")
	}
	other := errors.New("ffmpeg failed")
	if segmentRequestError(other) != other {
		t.Fatal("unexpected error was replaced")
	}
}

func TestGetSegmentOutOfRange(t *testing.T) {
	stream := &Stream{segments: []Segment{{channel: make(chan struct{})}}}
	for _, segment := range []int32{-1, 1} {
		_, err := stream.GetSegment(context.Background(), segment)
		if !errors.Is(err, ErrSegmentOutOfRange) {
			t.Fatalf("segment %d err = %v", segment, err)
		}
	}
}

func TestVideoStreamMissingTrack(t *testing.T) {
	fs := &FileStream{
		service: &PlaybackService{keyframeLock: runlock.NewRunLock[keyframeKey, *dto.Keyframe]()},
		Info: &dto.MediaInfoResult{
			Videos: []dto.MediaVideoResult{{Index: 0}},
		},
		videos: cmap.New[VideoKey, *VideoStream](),
	}
	_, err := fs.GetVideoIndex(context.Background(), 4, videoOriginal, "q")
	var target *apperr.Error
	if !errors.As(err, &target) || target.Status != http.StatusBadRequest || !errors.Is(err, apperr.ErrInvalidParams) {
		t.Fatalf("err = %v", err)
	}
}
