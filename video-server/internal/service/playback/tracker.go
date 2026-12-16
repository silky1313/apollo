package playback

import (
	"context"
	"fmt"
	"math"
	"runtime/debug"
	"time"

	"github.com/sirupsen/logrus"
)

const (
	trackerInactiveTime     = time.Hour
	trackerRetention        = 4 * time.Hour
	trackerSeekDistance     = 100
	trackerOrphanDistance   = 20
	trackerClientChanBuffer = 2048
)

// ClientInfo 是一次播放请求上报的观众状态。nil、-1 和 userID 0 表示这次请求没带对应信息。
type ClientInfo struct {
	client string
	userID uint64
	sha    string
	path   string // 只用于日志：collection + 相对路径
	video  *VideoKey
	audio  *AudioKey
	vhead  int32
	ahead  int32
}

// Tracker 在单独的 goroutine 里维护观众状态并回收没人看的转码。
type Tracker struct {
	clients       map[string]ClientInfo // key: clientId
	visitDate     map[string]time.Time  // key: clientId
	lastUsage     map[string]time.Time  // key: sha
	service       *PlaybackService
	deletedStream chan string
	snapshotReq   chan chan map[string]ClientInfo
	inactiveTime  time.Duration
	retention     time.Duration
	// testAfterDestroy 在 DestroyStreamIfOld 返回前于事件循环里调用，测试用来观察 map。
	testAfterDestroy func(sha string)
}

func NewTracker(service *PlaybackService) *Tracker {
	tracker := &Tracker{
		clients:       make(map[string]ClientInfo),
		visitDate:     make(map[string]time.Time),
		lastUsage:     make(map[string]time.Time),
		service:       service,
		deletedStream: make(chan string),
		snapshotReq:   make(chan chan map[string]ClientInfo),
		inactiveTime:  trackerInactiveTime,
		retention:     trackerRetention,
	}
	go tracker.start()
	return tracker
}

func (t *Tracker) start() {
	// tracker 停了之后 channel 不再被消费，回收也会停。panic 后重新拉起循环。
	defer func() {
		if recovered := recover(); recovered != nil {
			logrus.WithFields(logrus.Fields{
				"panic": fmt.Sprintf("%v", recovered),
				"stack": string(debug.Stack()),
			}).Error("tracker goroutine panicked; restarting")
			go t.start()
		}
	}()

	timer := time.NewTimer(t.inactiveTime)
	defer timer.Stop()
	for {
		// 先排空快照，避免分片上报把状态查询堵住。
		select {
		case reply := <-t.snapshotReq:
			reply <- t.cloneClients()
			continue
		default:
		}

		select {
		case info, ok := <-t.service.clientChan:
			if !ok {
				return
			}

			old, ok := t.clients[info.client]
			// 同一个人还在看同一个文件时，这次没带的字段沿用上次。
			if ok && old.sha == info.sha {
				if info.userID == 0 {
					info.userID = old.userID
				}
				if info.video == nil {
					info.video = old.video
				}
				if info.audio == nil {
					info.audio = old.audio
				}
				if info.vhead == -1 {
					info.vhead = old.vhead
				}
				if info.ahead == -1 {
					info.ahead = old.ahead
				}
			}

			t.clients[info.client] = info
			t.visitDate[info.client] = time.Now()
			t.lastUsage[info.sha] = time.Now()

			if ok && old.sha == info.sha {
				if old.audio != nil && (info.audio == nil || *info.audio != *old.audio) {
					t.KillAudioIfDead(old.sha, old.path, *old.audio)
				}
				if old.video != nil && (info.video == nil || *info.video != *old.video) {
					t.KillVideoIfDead(old.sha, old.path, *old.video)
				}
				if old.vhead != -1 && abs32(info.vhead-old.vhead) > trackerSeekDistance {
					t.KillOrphanedHeads(old.sha, old.video, nil)
				}
				if old.ahead != -1 && abs32(info.ahead-old.ahead) > trackerSeekDistance {
					t.KillOrphanedHeads(old.sha, nil, old.audio)
				}
			} else if ok {
				t.KillStreamIfDead(old.sha, old.path)
			}
		case <-timer.C:
			timer.Reset(t.inactiveTime)
			stale := make([]ClientInfo, 0)
			for client, date := range t.visitDate {
				if time.Since(date) < t.inactiveTime {
					continue
				}
				info := t.clients[client]
				delete(t.clients, client)
				delete(t.visitDate, client)
				stale = append(stale, info)
			}
			for _, info := range stale {
				if !t.KillStreamIfDead(info.sha, info.path) {
					audioCleanup := info.audio != nil && t.KillAudioIfDead(info.sha, info.path, *info.audio)
					videoCleanup := info.video != nil && t.KillVideoIfDead(info.sha, info.path, *info.video)
					if !audioCleanup || !videoCleanup {
						t.KillOrphanedHeads(info.sha, info.video, info.audio)
					}
				}
			}
		case sha := <-t.deletedStream:
			t.DestroyStreamIfOld(sha)
		case reply := <-t.snapshotReq:
			reply <- t.cloneClients()
		}
	}
}

// SnapshotClients 返回当前所有观众的快照
func (t *Tracker) SnapshotClients() map[string]ClientInfo {
	reply := make(chan map[string]ClientInfo)
	t.snapshotReq <- reply
	return <-reply
}

// 返回副本，避免调用方改到 tracker 内部的 map。
func (t *Tracker) cloneClients() map[string]ClientInfo {
	out := make(map[string]ClientInfo, len(t.clients))
	for clientID, info := range t.clients {
		out[clientID] = info
	}
	return out
}

func (t *Tracker) KillStreamIfDead(sha string, path string) bool {
	for _, info := range t.clients {
		if info.sha == sha {
			return false
		}
	}
	logrus.WithField("path", path).Info("nobody is watching stream, killing it")
	stream, ok := t.service.streams.Get(sha)
	if !ok {
		return false
	}
	go stream.Kill()
	time.AfterFunc(t.retention, func() {
		t.deletedStream <- sha
	})
	return true
}

func (t *Tracker) DestroyStreamIfOld(sha string) {
	defer func() {
		if t.testAfterDestroy != nil {
			t.testAfterDestroy(sha)
		}
	}()
	lastUsage, ok := t.lastUsage[sha]
	if !ok {
		return
	}
	if time.Since(lastUsage) < t.retention {
		return
	}
	// 在事件循环里删掉，避免按 sha 无限增长。目录删除放到异步 Destroy。
	delete(t.lastUsage, sha)
	stream, ok := t.service.streams.GetAndRemove(sha)
	if !ok {
		return
	}
	go stream.Destroy(context.WithoutCancel(context.Background()))
}

func (t *Tracker) KillAudioIfDead(sha string, path string, audio AudioKey) bool {
	for _, info := range t.clients {
		if info.sha == sha && info.audio != nil && *info.audio == audio {
			return false
		}
	}
	logrus.WithFields(logrus.Fields{
		"path":     path,
		"audioIdx": audio.idx,
		"quality":  audio.quality,
	}).Info("nobody is listening audio, killing it")
	stream, ok := t.service.streams.Get(sha)
	if !ok {
		return false
	}
	astream, aok := stream.audios.Get(audio)
	if !aok || astream == nil {
		return false
	}
	go astream.Kill()
	return true
}

func (t *Tracker) KillVideoIfDead(sha string, path string, video VideoKey) bool {
	for _, info := range t.clients {
		if info.sha == sha && info.video != nil && *info.video == video {
			return false
		}
	}
	logrus.WithFields(logrus.Fields{
		"path":     path,
		"videoIdx": video.idx,
		"quality":  video.quality,
	}).Info("nobody is watching video quality, killing it")
	stream, ok := t.service.streams.Get(sha)
	if !ok {
		return false
	}
	vstream, vok := stream.videos.Get(video)
	if !vok || vstream == nil {
		return false
	}
	go vstream.Kill()
	return true
}

// viewerPositions 是某条子流的观众快照。
type viewerPositions struct {
	// matched 表示有观众的 sha 和 key 与这条子流一致。没有匹配时回收它的全部 head。
	matched bool
	// unknown 表示匹配的观众里有人还没报分片位置。此时不做距离回收。
	unknown bool
	// heads 是已上报的分片位置。位置为 -1 的观众不放进来。
	heads []int32
}

func (t *Tracker) KillOrphanedHeads(sha string, video *VideoKey, audio *AudioKey) {
	var videos viewerPositions
	var audios viewerPositions
	if video != nil {
		videos = t.videoViewers(sha, *video)
	}
	if audio != nil {
		audios = t.audioViewers(sha, *audio)
	}
	go func() {
		stream, ok := t.service.streams.Get(sha)
		if !ok {
			return
		}
		if video != nil {
			if vstream, vok := stream.videos.Get(*video); vok && vstream != nil {
				applyOrphanHeads(&vstream.Stream, videos)
			}
		}
		if audio != nil {
			if astream, aok := stream.audios.Get(*audio); aok && astream != nil {
				applyOrphanHeads(&astream.Stream, audios)
			}
		}
	}()
}

func (t *Tracker) videoViewers(sha string, video VideoKey) viewerPositions {
	var positions viewerPositions
	for _, info := range t.clients {
		if info.sha != sha || info.video == nil || *info.video != video {
			continue
		}
		positions.matched = true
		if info.vhead == -1 {
			positions.unknown = true
			continue
		}
		positions.heads = append(positions.heads, info.vhead)
	}
	return positions
}

func (t *Tracker) audioViewers(sha string, audio AudioKey) viewerPositions {
	var positions viewerPositions
	for _, info := range t.clients {
		if info.sha != sha || info.audio == nil || *info.audio != audio {
			continue
		}
		positions.matched = true
		if info.ahead == -1 {
			positions.unknown = true
			continue
		}
		positions.heads = append(positions.heads, info.ahead)
	}
	return positions
}

func applyOrphanHeads(stream *Stream, positions viewerPositions) {
	// 没有客户端匹配，全部kill
	if !positions.matched {
		killOrphanedHeads(stream, nil)
		return
	}
	// 有人已经选了这条流，但还没请求分片。先别按距离杀，等位置或闲置超时。
	if positions.unknown {
		return
	}

	killOrphanedHeads(stream, positions.heads)
}

func killOrphanedHeads(stream *Stream, viewerHeads []int32) {
	ctx := context.WithoutCancel(context.Background())
	stream.lock.Lock()
	defer stream.lock.Unlock()
	for encoderID, head := range stream.heads {
		if head == DeletedHead {
			continue
		}
		distance := int32(math.MaxInt32)
		for _, viewer := range viewerHeads {
			distance = min(abs32(viewer-head.segment), distance)
		}
		if distance > trackerOrphanDistance {
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"path":      streamPath(stream),
				"encoderId": encoderID,
			}).Info("killing orphaned head")
			stream.killHead(encoderID)
		}
	}
}

func streamPath(stream *Stream) string {
	if stream.file != nil && stream.file.Info != nil {
		return stream.file.Info.SourcePath
	}
	return ""
}

func abs32(value int32) int32 {
	if value < 0 {
		return -value
	}
	return value
}
