package playback

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/telemetry"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/codes"
)

type Flags int32

const (
	AudioF   Flags = 1 << 0
	VideoF   Flags = 1 << 1
	CopyF    Flags = 1 << 2
	Transmux Flags = 1 << 3
)

// ErrSegmentOutOfRange 表示请求的分片序号不存在。
var ErrSegmentOutOfRange = errors.New("segment out of range")

// errSegmentTimeout 表示等到超时，分片仍没有被某个 head 写出来。
var errSegmentTimeout = errors.New("could not retrieve the selected segment")

// testSegmentWaitStarted 在决定等待已有 head 之后调用，测试借此在进入等待前杀掉该 head。
var testSegmentWaitStarted func()

// StreamHandle 提供这一路流的 ffmpeg 参数和分片路径。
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

// isSegmentReady 必须在持有 ts.lock 时调用。channel 已关闭表示分片可以读取。
func (ts *Stream) isSegmentReady(segment int32) bool {
	select {
	case <-ts.segments[segment].channel:
		return true
	default:
		return false
	}
}

func (ts *Stream) isSegmentTranscoding(segment int32) bool {
	for _, head := range ts.heads {
		if head.segment == segment {
			return true
		}
	}
	return false
}

func (ts *Stream) GetInit(ctx context.Context) (string, error) {
	ctx = context.WithoutCancel(ctx)
	encoder := ts.initEncoderId.Load()
	if encoder == -1 {
		if _, err := ts.GetSegment(ctx, 0); err != nil {
			return "", err
		}
		encoder = ts.initEncoderId.Load()
		if encoder == -1 {
			return "", fmt.Errorf("init segment not ready yet")
		}
	}
	return ts.handle.getInitPath(int(encoder)), nil
}

func (ts *Stream) GetSegment(ctx context.Context, segment int32) (string, error) {
	ctx = context.WithoutCancel(ctx)
	ts.lock.RLock()
	if segment < 0 || int(segment) >= len(ts.segments) {
		ts.lock.RUnlock()
		return "", ErrSegmentOutOfRange
	}
	ready := ts.isSegmentReady(segment)
	distance := 0.0
	scheduled := false
	if !ready {
		distance = ts.getMinEncoderDistance(segment)
		for _, head := range ts.heads {
			if head.segment <= segment && segment < head.end {
				scheduled = true
				break
			}
		}
	}
	readyChan := ts.segments[segment].channel
	ts.lock.RUnlock()

	if !ready {
		// 当前 head 离目标超过 60 秒，或根本没有 head 覆盖它时，新开一路编码。
		if distance > 60 || !scheduled {
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"segment":  segment,
				"distance": jsonDistance(distance),
			}).Info("creating new head")
			if err := ts.run(ctx, segment); err != nil {
				return "", err
			}
		} else {
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"segment":  segment,
				"distance": jsonDistance(distance),
			}).Info("waiting for segment")
			if testSegmentWaitStarted != nil {
				testSegmentWaitStarted()
			}
		}

		timeout := time.After(60 * time.Second)
	wait:
		for {
			select {
			case <-readyChan:
				break wait
			case <-timeout:
				return "", errSegmentTimeout
			case <-time.After(2 * time.Second):
			}
			ts.lock.RLock()
			scheduled = false
			for _, head := range ts.heads {
				if head.segment <= segment && segment < head.end {
					scheduled = true
					break
				}
			}
			ts.lock.RUnlock()
			if !scheduled {
				logrus.WithContext(ctx).WithField("segment", segment).Info("recreating dead head")
				if err := ts.run(ctx, segment); err != nil {
					return "", err
				}
			}
		}
	}
	ts.prepareNextSegments(ctx, segment)
	ts.lock.RLock()
	encoder := ts.segments[segment].encoder
	ts.lock.RUnlock()
	return fmt.Sprintf(ts.handle.getOutPath(encoder), segment), nil
}

func (ts *Stream) prepareNextSegments(ctx context.Context, segment int32) {
	ctx = context.WithoutCancel(ctx)
	// 音频编码很便宜，提前跑会抢视频的算力，所以只给视频预取。
	if ts.handle.getFlags()&VideoF == 0 {
		return
	}
	ts.lock.RLock()
	defer ts.lock.RUnlock()
	for i := segment + 1; i <= min(segment+10, int32(len(ts.segments)-1)); i++ {
		if ts.isSegmentReady(i) {
			continue
		}
		// 没人编码，或距离超过 60 秒加预取余量时，才新开 head。开一路就返回。
		if ts.getMinEncoderDistance(i) < 60+(5*float64(i-segment)) {
			continue
		}
		logrus.WithContext(ctx).WithField("segment", i).Info("creating new head for future segment")
		go func(start int32) {
			if err := ts.run(ctx, start); err != nil {
				logrus.WithContext(ctx).WithError(err).WithField("segment", start).Error("future segment transcode failed")
			}
		}(i)
		return
	}
}

// jsonDistance 把 Inf 收成字符串，避免 JSON 日志丢掉整行。
func jsonDistance(distance float64) any {
	if math.IsInf(distance, 0) || math.IsNaN(distance) {
		return fmt.Sprint(distance)
	}
	return distance
}

func (ts *Stream) getMinEncoderDistance(segment int32) float64 {
	target := ts.keyframes.Get(segment)
	if len(ts.heads) == 0 {
		return math.Inf(1)
	}
	distance := math.Inf(1)
	for _, head := range ts.heads {
		if head.segment < 0 || ts.keyframes.Get(head.segment) > target || segment >= head.end {
			continue
		}
		if gap := target - ts.keyframes.Get(head.segment); gap < distance {
			distance = gap
		}
	}
	return distance
}

func (ts *Stream) Kill() {
	ts.lock.Lock()
	defer ts.lock.Unlock()
	for id := range ts.heads {
		ts.killHead(id)
	}
}

// killHead 必须在持有 ts.lock 时调用。
func (ts *Stream) killHead(encoderID int) {
	head := ts.heads[encoderID]
	if head == DeletedHead || head.command == nil || head.command.Process == nil {
		return
	}
	_ = head.command.Process.Signal(os.Interrupt)
	ts.heads[encoderID] = DeletedHead
}

func (ts *Stream) decodeFlags() []string {
	if ts.file == nil || ts.file.service == nil || ts.file.service.hwAccel.name == "" {
		return nil
	}
	return ts.file.service.hwAccel.decodeFlags
}

func (ts *Stream) run(ctx context.Context, start int32) error {
	ctx = context.WithoutCancel(ctx)
	length, isDone := ts.keyframes.Length()
	end := min(start+100, length)
	// 分析还没结束时留一个分片做精确切割的重叠，不编码最后两段。
	if !isDone {
		end -= 2
	}
	ts.lock.Lock()
	// 关键帧 listener 可能还没把 segments 长到 Length()。先夹到已分配的长度，避免持锁时越界。
	if end > int32(len(ts.segments)) {
		end = int32(len(ts.segments))
	}
	for i := start; i < end; i++ {
		if ts.isSegmentReady(i) || ts.isSegmentTranscoding(i) {
			end = i
			break
		}
	}
	if start >= end {
		ts.lock.Unlock()
		return nil
	}
	encoderID := len(ts.heads)
	ts.heads = append(ts.heads, Head{segment: start, end: end, command: nil})
	ts.lock.Unlock()

	logrus.WithContext(ctx).WithFields(logrus.Fields{
		"encoderId": encoderID,
		"path":      ts.file.Info.SourcePath,
		"start":     start,
		"end":       end,
		"length":    length,
	}).Info("starting transcode")

	// 是否原样copy audio
	copyAudio := ts.handle.getFlags()&(AudioF|CopyF) == (AudioF | CopyF)
	// -ss 和 -to 落点不精确，多带一个分片，再交给 -f hls 按关键帧切开。
	startRef := float64(0)
	startSegment := start
	if start != 0 {
		if !copyAudio {
			// 需要多一个分片当上下问
			startSegment = start - 1
		}
		if ts.handle.getFlags()&AudioF != 0 {
			startRef = ts.keyframes.Get(startSegment)
		} else if startSegment+1 == length {
			// 最后一个分片的中间点
			startRef = (ts.keyframes.Get(startSegment) + ts.file.Info.Duration) / 2
		} else {
			// 视频把 -ss 放在两个关键帧中间，避免 seek 落到上一个关键帧。音频不能这么做，前面需要上下文。
			startRef = (ts.keyframes.Get(startSegment) + ts.keyframes.Get(startSegment+1)) / 2
		}
	}
	endPadding := int32(1)
	if end == length {
		endPadding = 0
	} else if copyAudio {
		endPadding++
	}
	segments := ts.keyframes.Slice(startSegment+1, end+endPadding)
	if len(segments) == 0 {
		segments = []float64{9999999}
	}

	outPath := ts.handle.getOutPath(encoderID)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		ts.dropHead(encoderID)
		return err
	}

	args := []string{"-nostats", "-hide_banner", "-loglevel", "warning"}
	if ts.handle.getFlags()&VideoF != 0 {
		args = append(args, ts.decodeFlags()...)
	}
	if startRef != 0 {
		if ts.handle.getFlags()&VideoF != 0 {
			args = append(args, "-noaccurate_seek")
		}
		args = append(args, "-ss", fmt.Sprintf("%.6f", startRef))
	}
	if end+1 < length && !copyAudio {
		endRef := ts.keyframes.Get(end + 1)
		if startRef != 0 {
			endRef += startRef - ts.keyframes.Get(startSegment)
		}
		args = append(args, "-to", fmt.Sprintf("%.6f", endRef))
	}
	args = append(args,
		"-fflags", "+genpts",
		"-i", ts.file.Info.SourcePath,
		"-copyts",
		"-muxdelay", "0",
	)
	if copyAudio {
		if startRef != 0 {
			args = append(args, "-ss", fmt.Sprintf("%.6f", startRef))
		}
		if end+1 < length {
			duration := ts.keyframes.Get(end+1) - ts.keyframes.Get(startSegment)
			args = append(args, "-t", fmt.Sprintf("%.6f", duration))
		}
		args = append(args, "-copytb", "1")
		if startRef != 0 {
			args = append(args, "-output_ts_offset", fmt.Sprintf("%.6f", startRef))
		}
	} else {
		args = append(args, "-start_at_zero")
	}
	args = append(args, ts.handle.getTranscodeArgs(formatSegmentTimes(segments))...)
	args = append(args,
		"-f", "hls",
		"-hls_segment_type", "fmp4",
		// 强制关键帧有舍入误差。0.05 比 24fps 半帧稍宽，短分片上再放大就会把上一段再播一遍。
		"-hls_time_delta", "0.05",
		"-hls_fmp4_init_filename", ts.handle.getInitPath(encoderID),
		// 各窗口共用同一个 init。关掉 edit list，避免某个窗口的起始偏移写进 moov。
		// absolute_tfdt 把 -copyts 的时间写进 tfdt，后开的窗口才和片头在同一条时间线上。
		"-hls_segment_options", "use_editlist=0:strict=experimental:movflags=+absolute_tfdt",
		"-hls_times", formatSegmentTimes(segmentDurations(segments, ts.keyframes.Get(startSegment))),
		"-start_number", fmt.Sprint(startSegment),
		"-hls_segment_filename", outPath,
		"-hls_list_size", "1",
		"pipe:1",
	)

	ctx, span := telemetry.StartSpan(ctx, "ffmpeg")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	logrus.WithContext(ctx).WithField("args", strings.Join(cmd.Args, " ")).Info("running ffmpeg")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.End()
		ts.dropHead(encoderID)
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.End()
		ts.dropHead(encoderID)
		return err
	}
	ts.lock.Lock()
	ts.heads[encoderID].command = cmd
	ts.lock.Unlock()

	processedDone := make(chan struct{})
	go func(ctx context.Context) {
		defer close(processedDone)
		scanner := bufio.NewScanner(stdout)
		format := filepath.Base(outPath)
		shouldStop := false
		prevSegment := int32(-1)
		for scanner.Scan() {
			var segment int32
			// stdout 是只保留最新一条分片的 m3u8。其余 #EXT 行匹配不上。
			if n, _ := fmt.Sscanf(filepath.Base(scanner.Text()), format, &segment); n != 1 {
				continue
			}
			if segment == prevSegment {
				continue
			}
			prevSegment = segment
			if segment < start {
				continue
			}

			ts.initEncoderId.CompareAndSwap(-1, int64(encoderID))
			ts.lock.Lock()
			if ts.heads[encoderID] == DeletedHead {
				ts.lock.Unlock()
				return
			}
			ts.heads[encoderID].segment = segment
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"segment":   segment,
				"encoderId": encoderID,
			}).Info("segment got ready")
			if ts.isSegmentReady(segment) {
				cmd.Process.Signal(os.Interrupt)
				logrus.WithContext(ctx).WithFields(logrus.Fields{
					"segment":   segment,
					"encoderId": encoderID,
				}).Info("killing ffmpeg because segment already ready")
				shouldStop = true
			} else if end < length-1 && segment == end {
				_ = os.Remove(fmt.Sprintf(ts.handle.getOutPath(encoderID), segment))
				shouldStop = true
			} else {
				ts.segments[segment].encoder = encoderID
				close(ts.segments[segment].channel)
				if segment == end-1 {
					shouldStop = true
				} else if ts.isSegmentReady(segment + 1) {
					cmd.Process.Signal(os.Interrupt)
					logrus.WithContext(ctx).WithFields(logrus.Fields{
						"segment":   segment,
						"encoderId": encoderID,
					}).Info("killing ffmpeg because next segment is ready")
					shouldStop = true
				}
			}
			ts.lock.Unlock()
			if shouldStop {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			logrus.WithContext(ctx).WithError(err).Warn("error reading ffmpeg stdout")
		}
	}(ctx)

	go func(ctx context.Context) {
		defer span.End()
		err := cmd.Wait()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 255 {
			logrus.WithContext(ctx).WithField("encoderId", encoderID).Info("ffmpeg was killed by us")
		} else if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"encoderId": encoderID,
				"err":       err,
				"stderr":    stderr.String(),
			}).Error("ffmpeg occured an error")
		} else {
			logrus.WithContext(ctx).WithField("encoderId", encoderID).Info("ffmpeg finished successfully")
		}
		<-processedDone
		ts.lock.Lock()
		defer ts.lock.Unlock()
		ts.heads[encoderID] = DeletedHead
	}(ctx)
	return nil
}

func (ts *Stream) dropHead(encoderID int) {
	ts.lock.Lock()
	defer ts.lock.Unlock()
	if encoderID >= 0 && encoderID < len(ts.heads) {
		ts.heads[encoderID] = DeletedHead
	}
}

func segmentDurations(segments []float64, origin float64) []float64 {
	durations := make([]float64, len(segments))
	for i, segment := range segments {
		durations[i] = segment - origin
	}
	return durations
}

func formatSegmentTimes(segments []float64) string {
	parts := make([]string, len(segments))
	for i, segment := range segments {
		parts[i] = fmt.Sprintf("%.6f", segment)
	}
	return strings.Join(parts, ",")
}
