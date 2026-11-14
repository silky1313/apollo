package playback

import (
	"context"
	"errors"
	"net/http"
	"testing"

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
