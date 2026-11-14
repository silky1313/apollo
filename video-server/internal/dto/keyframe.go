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
