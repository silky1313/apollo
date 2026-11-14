package playback

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/sirupsen/logrus"
)

const (
	minKeyframeTime  = 5.0
	minKeyframeCount = 3
)

// keyframeKey 区分同一个文件里的视频轨和音轨。
type keyframeKey struct {
	sha     string
	isVideo bool
	index   uint32
}

func storedKeyframe(raw []byte, index int) *dto.Keyframe {
	times, ok, err := decodeKeyframes(raw)
	if err != nil {
		logrus.WithError(err).WithField("index", index).Error("couldn't decode stored keyframes")
		return nil
	}
	if !ok {
		return nil
	}
	return &dto.Keyframe{
		Keyframes: times,
		IsDone:    true,
		Info:      &dto.KeyframeInfo{},
	}
}

func (s *PlaybackService) getKeyframes(ctx context.Context, fs *FileStream, isVideo bool, idx uint32) (*dto.Keyframe, error) {
	info := fs.Info
	if isVideo && (info == nil || int(idx) >= len(info.Videos)) {
		return nil, apperr.ErrInvalidParams.Wrap(fmt.Errorf("no video track with index %d", idx))
	}
	if !isVideo && (info == nil || int(idx) >= len(info.Audios)) {
		return nil, apperr.ErrInvalidParams.Wrap(fmt.Errorf("no audio track with index %d", idx))
	}

	info.Lock()
	var ret *dto.Keyframe
	if isVideo && info.Videos[idx].Keyframes != nil {
		ret = info.Videos[idx].Keyframes
	}
	if !isVideo && info.Audios[idx].Keyframes != nil {
		ret = info.Audios[idx].Keyframes
	}
	info.Unlock()
	if ret != nil {
		return ret, nil
	}

	getRunning, set := s.keyframeLock.Start(keyframeKey{
		sha:     info.SHA,
		isVideo: isVideo,
		index:   idx,
	})
	if getRunning != nil {
		return getRunning()
	}

	info.Lock()
	if isVideo && info.Videos[idx].Keyframes != nil {
		ret = info.Videos[idx].Keyframes
	}
	if !isVideo && info.Audios[idx].Keyframes != nil {
		ret = info.Audios[idx].Keyframes
	}
	if ret != nil {
		info.Unlock()
		return set(ret, nil)
	}
	kf := &dto.Keyframe{
		IsDone: false,
		Info:   &dto.KeyframeInfo{},
	}
	kf.Info.Ready.Add(1)
	if isVideo {
		info.Videos[idx].Keyframes = kf
	} else {
		info.Audios[idx].Keyframes = kf
	}
	info.Unlock()

	go func(ctx context.Context) {
		ctx = context.WithoutCancel(ctx)
		defer func() {
			if recovered := recover(); recovered != nil {
				logrus.WithContext(ctx).WithField("path", fs.Info.SourcePath).
					Errorf("recovered from panic while extracting keyframes: %v", recovered)
			}
		}()
		var err error
		if isVideo {
			err = getVideoKeyframes(ctx, fs.Info.SourcePath, idx, kf)
		} else {
			err = getAudioKeyframes(ctx, fs.Info, idx, kf)
		}
		if err != nil {
			kf.Info.Ready.Done()
			logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{
				"path":    fs.Info.SourcePath,
				"isVideo": isVideo,
				"index":   idx,
			}).Error("couldn't retrieve keyframes")
			return
		}

		kf.Info.Ready.Wait()
		kf.Info.Mutex.RLock()
		times := append([]float64(nil), kf.Keyframes...)
		kf.Info.Mutex.RUnlock()
		if isVideo {
			err = s.persistVideoKeyframes(ctx, fs.Info.SHA, idx, times)
		} else {
			err = s.persistAudioKeyframes(ctx, fs.Info.SHA, idx, times)
		}
		if err != nil {
			logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{
				"sha":     fs.Info.SHA,
				"isVideo": isVideo,
				"index":   idx,
			}).Error("couldn't store keyframes")
		}
	}(ctx)
	return set(kf, nil)
}

func (s *PlaybackService) persistVideoKeyframes(ctx context.Context, sha string, index uint32, times []float64) error {
	if s.mediaInfos == nil {
		return fmt.Errorf("media info repository is unavailable")
	}
	payload, err := encodeKeyframes(times)
	if err != nil {
		return err
	}
	if err := s.mediaInfos.UpdateVideoKeyframesBySHA(ctx, sha, int(index), payload); err != nil {
		return err
	}
	return s.mediaInfos.UpdateKeyframeVersionBySHA(ctx, sha, keyframesVersion)
}

func (s *PlaybackService) persistAudioKeyframes(ctx context.Context, sha string, index uint32, times []float64) error {
	if s.mediaInfos == nil {
		return fmt.Errorf("media info repository is unavailable")
	}
	payload, err := encodeKeyframes(times)
	if err != nil {
		return err
	}
	if err := s.mediaInfos.UpdateAudioKeyframesBySHA(ctx, sha, int(index), payload); err != nil {
		return err
	}
	return s.mediaInfos.UpdateKeyframeVersionBySHA(ctx, sha, keyframesVersion)
}

// getVideoKeyframes 读取视频轨的关键帧并写入 kf。
// 全部读完或出错时返回。第一批达到 5 秒且至少 3 个关键帧时放行，之后每 100 个追加，满 500 后每 500 个追加。
// 返回错误时还没放行，由调用方 Done。
func getVideoKeyframes(ctx context.Context, sourcePath string, index uint32, kf *dto.Keyframe) error {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-loglevel", "error",
		"-select_streams", fmt.Sprintf("V:%d", index),
		"-show_entries", "packet=pts_time,flags",
		"-fflags", "+genpts",
		"-of", "csv=print_section=0",
		sourcePath,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()

	scanner := bufio.NewScanner(stdout)
	ret := make([]float64, 0, 1000)
	limit := 100
	done := 0
	notified := false

	for scanner.Scan() {
		frame := scanner.Text()
		if frame == "" {
			continue
		}
		x := strings.Split(frame, ",")
		pts, flags := x[0], x[1]
		// 没有关键帧，或包比帧多时，最后一个包的 pts 是 N/A。
		if pts == "N/A" {
			break
		}
		if flags[0] != 'K' {
			continue
		}
		fpts, err := strconv.ParseFloat(pts, 64)
		if err != nil {
			return fmt.Errorf("invalid keyframe time %q: %w", pts, err)
		}

		ret = append(ret, fpts)
		shouldNotify := !notified && fpts >= minKeyframeTime && len(ret) >= minKeyframeCount
		if len(ret) == limit || shouldNotify {
			kf.Add(ret)
			if done == 0 {
				kf.Info.Ready.Done()
			} else if done >= 500 {
				limit = 500
			}
			done += limit
			ret = ret[:0]
			notified = true
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	kf.Add(ret)
	kf.IsDone = true
	if done == 0 {
		kf.Info.Ready.Done()
	}
	return nil
}

// getAudioKeyframes 读取音轨的包时间并写入 kf。
// 每 4 秒取 1 秒的包，分片边界落在真实包时间上。
// 全部读完或出错时返回。第一批达到 5 秒且至少 3 个时间点时放行，之后每 100 个追加，满 500 后每 500 个追加。
// 返回错误时还没放行，由调用方 Done。
func getAudioKeyframes(ctx context.Context, info *dto.MediaInfoResult, index uint32, kf *dto.Keyframe) error {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-loglevel", "error",
		"-select_streams", fmt.Sprintf("a:%d", index),
		"-show_entries", "packet=pts_time",
		"-fflags", "+genpts",
		"-read_intervals", audioReadIntervals(info.Duration),
		"-of", "csv=print_section=0",
		info.SourcePath,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()

	scanner := bufio.NewScanner(stdout)
	ret := make([]float64, 0, 200)
	limit := 100
	done := 0
	notified := false

	for scanner.Scan() {
		pts := strings.TrimSuffix(scanner.Text(), ",")
		if pts == "" || pts == "N/A" {
			continue
		}
		fpts, err := strconv.ParseFloat(pts, 64)
		if err != nil {
			return fmt.Errorf("invalid audio packet time %q: %w", pts, err)
		}

		ret = append(ret, fpts)
		shouldNotify := !notified && fpts >= minKeyframeTime && len(ret) >= minKeyframeCount
		if len(ret) == limit || shouldNotify {
			kf.Add(ret)
			if done == 0 {
				kf.Info.Ready.Done()
			} else if done >= 500 {
				limit = 500
			}
			done += limit
			ret = ret[:0]
			notified = true
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	kf.Add(ret)
	kf.IsDone = true
	if done == 0 {
		kf.Info.Ready.Done()
	}
	return nil
}

// audioReadIntervals 生成 ffprobe 的取样区间：0%+#1,4%+#1,...，每 4 秒读 1 秒。
func audioReadIntervals(duration float64) string {
	count := int(duration/4) + 1
	parts := make([]string, count)
	for i := range parts {
		parts[i] = fmt.Sprintf("%d%%+#1", i*4)
	}
	return strings.Join(parts, ",")
}

// encodeKeyframes 把内存中的 []float64 编成 JSON 文本再写入 JSON 列。模型用 []byte 承接这段文本。
func encodeKeyframes(times []float64) ([]byte, error) {
	if times == nil {
		times = []float64{}
	}
	return json.Marshal(times)
}

// decodeKeyframes 把 JSON 列里的文本还原成 []float64。空和 null 表示还没提取。
func decodeKeyframes(raw []byte) ([]float64, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, false, nil
	}
	var times []float64
	if err := json.Unmarshal(trimmed, &times); err != nil {
		return nil, false, err
	}
	if times == nil {
		times = []float64{}
	}
	return times, true, nil
}
