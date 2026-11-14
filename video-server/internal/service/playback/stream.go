package playback

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/silky1313/apollo/video-server/internal/dto"
)

type Flags int32

const (
	AudioF   Flags = 1 << 0
	VideoF   Flags = 1 << 1
	CopyF    Flags = 1 << 2
	Transmux Flags = 1 << 3
)

// StreamHandle 是后续转码参数。index 播放列表还不调用这些方法。
type StreamHandle interface {
	getTranscodeArgs(segments string) []string
	getOutPath(encoderID int) string
	getInitPath(encoderID int) string
	getFlags() Flags
}

type Stream struct {
	handle        StreamHandle
	ready         sync.WaitGroup
	file          *FileStream
	keyframes     *dto.Keyframe
	segments      []Segment
	heads         []Head
	lock          sync.RWMutex
	initEncoderId atomic.Int64
}

type Segment struct {
	// channel 未关闭表示分片还没准备好，关闭表示可以读取。
	channel chan struct{}
	encoder int
}

type Head struct {
	segment int32
	end     int32
	command *exec.Cmd
}

var DeletedHead = Head{
	segment: -1,
	end:     -1,
	command: nil,
}

func NewStream(ctx context.Context, file *FileStream, keyframes *dto.Keyframe, handle StreamHandle, ret *Stream) {
	ctx = context.WithoutCancel(ctx)
	ret.handle = handle
	ret.file = file
	ret.keyframes = keyframes
	ret.heads = make([]Head, 0)
	ret.initEncoderId.Store(-1)

	ret.ready.Add(1)
	go func() {
		// 这里 wait 代表第一批关键帧已经解析出来了。
		keyframes.Info.Ready.Wait()

		length, isDone := keyframes.Length()
		ret.segments = make([]Segment, length, max(length, 2000))
		for seg := range ret.segments {
			ret.segments[seg].channel = make(chan struct{})
		}

		if !isDone {
			keyframes.AddListener(func(keyframesLen int) {
				ret.lock.Lock()
				defer ret.lock.Unlock()
				oldLength := len(ret.segments)
				// 容量够就直接延长切片，不够再扩容。
				if cap(ret.segments) > keyframesLen {
					ret.segments = ret.segments[:keyframesLen]
				} else {
					ret.segments = append(ret.segments, make([]Segment, keyframesLen-oldLength)...)
				}
				for seg := oldLength; seg < keyframesLen; seg++ {
					ret.segments[seg].channel = make(chan struct{})
				}
			})
		}
		ret.ready.Done()
	}()
}

func (ts *Stream) GetIndex(_ context.Context, query string) (string, error) {
	length, isDone := ts.keyframes.Length()
	var index strings.Builder
	fmt.Fprintf(&index, `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-PLAYLIST-TYPE:EVENT
#EXT-X-START:TIME-OFFSET=0
#EXT-X-TARGETDURATION:4
#EXT-X-MEDIA-SEQUENCE:0
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MAP:URI="init.mp4?%s"
`, query)

	// 分析还在进行时，最后两个关键帧只用来给下一段对齐，先不公布。
	last := length - 1
	if !isDone {
		last = length - 2
	}
	for segment := int32(0); segment < last; segment++ {
		fmt.Fprintf(&index, "#EXTINF:%.6f\n", ts.keyframes.Get(segment+1)-ts.keyframes.Get(segment))
		fmt.Fprintf(&index, "segment-%d.mp4?%s\n", segment, query)
	}
	if isDone && length > 0 {
		fmt.Fprintf(&index, "#EXTINF:%.6f\n", ts.file.Info.Duration-ts.keyframes.Get(length-1))
		fmt.Fprintf(&index, "segment-%d.mp4?%s\n", length-1, query)
		index.WriteString("#EXT-X-ENDLIST")
	}
	return index.String(), nil
}
