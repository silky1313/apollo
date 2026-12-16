package dto

import "sync"

// Keyframe 保存一条轨道的关键帧时间。第一批到达前 Info.Ready 不放行。
type Keyframe struct {
	Keyframes []float64
	IsDone    bool
	Info      *KeyframeInfo
}

// KeyframeInfo 负责关键帧列表的并发访问。Listeners 在后续分片扩展时接收新长度。
type KeyframeInfo struct {
	Ready     sync.WaitGroup
	Mutex     sync.RWMutex
	Listeners []func(keyframesLen int)
}

func (kf *Keyframe) Get(idx int32) float64 {
	kf.Info.Mutex.RLock()
	defer kf.Info.Mutex.RUnlock()
	return kf.Keyframes[idx]
}

// At 在下标越界时返回 false。Get 直接按下标读取。
func (kf *Keyframe) At(idx int32) (float64, bool) {
	if kf == nil || idx < 0 {
		return 0, false
	}
	length, _ := kf.Length()
	if idx >= length {
		return 0, false
	}
	return kf.Get(idx), true
}

// Slice 返回 [start, end) 的关键帧时间。分析还没结束时返回副本，避免调用方读到后续追加。
func (kf *Keyframe) Slice(start int32, end int32) []float64 {
	if end <= start {
		return []float64{}
	}
	kf.Info.Mutex.RLock()
	defer kf.Info.Mutex.RUnlock()

	if start < 0 {
		start = 0
	}
	if end > int32(len(kf.Keyframes)) {
		end = int32(len(kf.Keyframes))
	}
	if end <= start {
		return []float64{}
	}

	ref := kf.Keyframes[start:end]
	if kf.IsDone {
		return ref
	}
	ret := make([]float64, end-start)
	copy(ret, ref)
	return ret
}

func (kf *Keyframe) Length() (int32, bool) {
	kf.Info.Mutex.RLock()
	defer kf.Info.Mutex.RUnlock()
	return int32(len(kf.Keyframes)), kf.IsDone
}

func (kf *Keyframe) Add(values []float64) {
	kf.Info.Mutex.Lock()
	kf.Keyframes = append(kf.Keyframes, values...)
	newLen := len(kf.Keyframes)
	kf.Info.Mutex.Unlock()

	for _, listener := range kf.Info.Listeners {
		listener(newLen)
	}
}

func (kf *Keyframe) AddListener(callback func(keyframesLen int)) {
	kf.Info.Mutex.Lock()
	defer kf.Info.Mutex.Unlock()
	kf.Info.Listeners = append(kf.Info.Listeners, callback)
}
