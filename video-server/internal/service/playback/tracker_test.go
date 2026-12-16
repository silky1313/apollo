package playback

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
)

type headRef struct {
	stream *Stream
	cmd    *exec.Cmd
	index  int
}

func (h headRef) waitDeleted(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h.stream.lock.RLock()
		deleted := h.index < len(h.stream.heads) && h.stream.heads[h.index] == DeletedHead
		h.stream.lock.RUnlock()
		if deleted {
			h.waitExit(t)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("head %d still running", h.index)
}

func (h headRef) waitExit(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_ = h.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("process did not exit")
	}
}

func (h headRef) assertAlive(t *testing.T) {
	t.Helper()
	time.Sleep(150 * time.Millisecond)
	h.assertAliveNow(t)
}

func (h headRef) assertAliveNow(t *testing.T) {
	t.Helper()
	h.stream.lock.RLock()
	defer h.stream.lock.RUnlock()
	if h.index >= len(h.stream.heads) || h.stream.heads[h.index] == DeletedHead {
		t.Fatalf("head %d was killed", h.index)
	}
}

func testService() *PlaybackService {
	return &PlaybackService{
		streams:    cmap.New[string, *FileStream](),
		clientChan: make(chan ClientInfo, trackerClientChanBuffer),
	}
}

func testTracker(service *PlaybackService) *Tracker {
	return &Tracker{
		clients:       make(map[string]ClientInfo),
		visitDate:     make(map[string]time.Time),
		lastUsage:     make(map[string]time.Time),
		service:       service,
		deletedStream: make(chan string),
		snapshotReq:   make(chan chan map[string]ClientInfo),
		inactiveTime:  time.Hour,
		retention:     time.Hour,
	}
}

func addFile(t *testing.T, service *PlaybackService, sha string) *FileStream {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "segment"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	stream := &FileStream{
		service: service,
		out:     dir,
		videos:  cmap.New[VideoKey, *VideoStream](),
		audios:  cmap.New[AudioKey, *AudioStream](),
		Info:    &dto.MediaInfoResult{SourcePath: sha},
	}
	service.streams.Set(sha, stream)
	return stream
}

func startSleep(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process == nil {
			return
		}
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd
}

func addVideoHeads(t *testing.T, file *FileStream, key VideoKey, segments ...int32) []headRef {
	t.Helper()
	stream := &VideoStream{quality: key.quality}
	stream.file = file
	stream.heads = make([]Head, len(segments))
	refs := make([]headRef, len(segments))
	for i, segment := range segments {
		cmd := startSleep(t)
		stream.heads[i] = Head{segment: segment, end: segment + 100, command: cmd}
		refs[i] = headRef{stream: &stream.Stream, cmd: cmd, index: i}
	}
	file.videos.Set(key, stream)
	return refs
}

func addAudioHeads(t *testing.T, file *FileStream, key AudioKey, segments ...int32) []headRef {
	t.Helper()
	stream := &AudioStream{quality: key.quality}
	stream.file = file
	stream.heads = make([]Head, len(segments))
	refs := make([]headRef, len(segments))
	for i, segment := range segments {
		cmd := startSleep(t)
		stream.heads[i] = Head{segment: segment, end: segment + 100, command: cmd}
		refs[i] = headRef{stream: &stream.Stream, cmd: cmd, index: i}
	}
	file.audios.Set(key, stream)
	return refs
}

func viewer(client, sha string, video *VideoKey, audio *AudioKey, vhead, ahead int32) ClientInfo {
	return ClientInfo{
		client: client,
		sha:    sha,
		path:   sha,
		video:  video,
		audio:  audio,
		vhead:  vhead,
		ahead:  ahead,
	}
}

func TestTrackerSwitchVideoQuality(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	oldKey := VideoKey{idx: 0, quality: video1080p}
	newKey := VideoKey{idx: 0, quality: video720p}
	old := addVideoHeads(t, file, oldKey, 10)[0]
	fresh := addVideoHeads(t, file, newKey, 10)[0]
	tracker.service.clientChan <- viewer("c", "sha", &oldKey, nil, 10, -1)
	tracker.service.clientChan <- viewer("c", "sha", &newKey, nil, -1, -1)
	old.waitDeleted(t)
	fresh.assertAliveNow(t)
}

func TestTrackerKeepsQualityWhileAnotherClientWatches(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	shared := VideoKey{idx: 0, quality: video1080p}
	other := VideoKey{idx: 0, quality: video720p}
	head := addVideoHeads(t, file, shared, 10)[0]
	tracker.service.clientChan <- viewer("a", "sha", &shared, nil, 10, -1)
	tracker.service.clientChan <- viewer("b", "sha", &shared, nil, 10, -1)
	tracker.service.clientChan <- viewer("a", "sha", &other, nil, 10, -1)
	head.assertAlive(t)
}

func TestTrackerSwitchAudio(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	oldKey := AudioKey{idx: 0, quality: audio192k}
	newKey := AudioKey{idx: 1, quality: audio192k}
	old := addAudioHeads(t, file, oldKey, 4)[0]
	fresh := addAudioHeads(t, file, newKey, 4)[0]
	tracker.service.clientChan <- viewer("c", "sha", nil, &oldKey, -1, 4)
	tracker.service.clientChan <- viewer("c", "sha", nil, &newKey, -1, -1)
	old.waitDeleted(t)
	fresh.assertAliveNow(t)
}

func TestTrackerVideoSeekKillsDistantHead(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	key := VideoKey{idx: 0, quality: video1080p}
	heads := addVideoHeads(t, file, key, 100, 250)
	tracker.service.clientChan <- viewer("c", "sha", &key, nil, 100, -1)
	tracker.service.clientChan <- viewer("c", "sha", &key, nil, 250, -1)
	heads[0].waitDeleted(t)
	heads[1].assertAliveNow(t)
}

func TestTrackerCrossFileSeekDoesNotProtect(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	fileA := addFile(t, service, "a")
	fileB := addFile(t, service, "b")
	key := VideoKey{idx: 0, quality: video1080p}
	headA := addVideoHeads(t, fileA, key, 500)[0]
	headsB := addVideoHeads(t, fileB, key, 490, 800)
	tracker.service.clientChan <- viewer("a", "a", &key, nil, 500, -1)
	tracker.service.clientChan <- viewer("b", "b", &key, nil, 490, -1)
	tracker.service.clientChan <- viewer("b", "b", &key, nil, 800, -1)
	headsB[0].waitDeleted(t)
	headsB[1].assertAliveNow(t)
	headA.assertAliveNow(t)
}

func TestTrackerCrossQualityDoesNotProtect(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "b")
	low := VideoKey{idx: 0, quality: video720p}
	high := VideoKey{idx: 0, quality: video1080p}
	headLow := addVideoHeads(t, file, low, 500)[0]
	headsHigh := addVideoHeads(t, file, high, 490, 800)
	tracker.service.clientChan <- viewer("low", "b", &low, nil, 500, -1)
	tracker.service.clientChan <- viewer("high", "b", &high, nil, 490, -1)
	tracker.service.clientChan <- viewer("high", "b", &high, nil, 800, -1)
	headsHigh[0].waitDeleted(t)
	headsHigh[1].assertAliveNow(t)
	headLow.assertAliveNow(t)
}

func TestTrackerCrossVideoIndexDoesNotProtect(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	other := VideoKey{idx: 1, quality: video1080p}
	target := VideoKey{idx: 0, quality: video1080p}
	headOther := addVideoHeads(t, file, other, 500)[0]
	heads := addVideoHeads(t, file, target, 490, 800)
	tracker.service.clientChan <- viewer("other", "sha", &other, nil, 500, -1)
	tracker.service.clientChan <- viewer("target", "sha", &target, nil, 490, -1)
	tracker.service.clientChan <- viewer("target", "sha", &target, nil, 800, -1)
	heads[0].waitDeleted(t)
	heads[1].assertAliveNow(t)
	headOther.assertAliveNow(t)
}

func TestTrackerAudioSeekIgnoresOtherKeys(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	target := AudioKey{idx: 0, quality: audio192k}
	otherTrack := AudioKey{idx: 1, quality: audio192k}
	otherQuality := AudioKey{idx: 0, quality: audio128k}
	video := VideoKey{idx: 0, quality: video1080p}
	heads := addAudioHeads(t, file, target, 490, 800)
	headTrack := addAudioHeads(t, file, otherTrack, 500)[0]
	headQuality := addAudioHeads(t, file, otherQuality, 500)[0]
	headVideo := addVideoHeads(t, file, video, 500)[0]
	tracker.service.clientChan <- viewer("video", "sha", &video, nil, 500, -1)
	tracker.service.clientChan <- viewer("track", "sha", nil, &otherTrack, -1, 500)
	tracker.service.clientChan <- viewer("quality", "sha", nil, &otherQuality, -1, 500)
	tracker.service.clientChan <- viewer("target", "sha", nil, &target, -1, 490)
	tracker.service.clientChan <- viewer("target", "sha", nil, &target, -1, 800)
	heads[0].waitDeleted(t)
	heads[1].assertAliveNow(t)
	headTrack.assertAliveNow(t)
	headQuality.assertAliveNow(t)
	headVideo.assertAliveNow(t)
}

func TestTrackerNearbyViewerKeepsHead(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	key := VideoKey{idx: 0, quality: video1080p}
	head := addVideoHeads(t, file, key, 490)[0]
	tracker.service.clientChan <- viewer("near", "sha", &key, nil, 500, -1)
	tracker.service.clientChan <- viewer("far", "sha", &key, nil, 490, -1)
	tracker.service.clientChan <- viewer("far", "sha", &key, nil, 800, -1)
	head.assertAlive(t)
}

func TestTrackerNoMatchingViewerKillsTargetOnly(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	fileA := addFile(t, service, "a")
	fileB := addFile(t, service, "b")
	keyA := VideoKey{idx: 0, quality: video1080p}
	keyB := VideoKey{idx: 0, quality: video1080p}
	otherB := VideoKey{idx: 0, quality: video720p}
	headA := addVideoHeads(t, fileA, keyA, 500)[0]
	headOther := addVideoHeads(t, fileB, otherB, 500)[0]
	headB := addVideoHeads(t, fileB, keyB, 200)[0]
	viewerA := viewer("a", "a", &keyA, nil, 500, -1)
	viewerB := viewer("b", "b", &otherB, nil, 500, -1)
	tracker.clients[viewerA.client] = viewerA
	tracker.clients[viewerB.client] = viewerB
	tracker.KillOrphanedHeads("b", &keyB, nil)
	headB.waitDeleted(t)
	headA.assertAliveNow(t)
	headOther.assertAliveNow(t)
}

func TestTrackerOrphanDistanceBoundary(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	key := VideoKey{idx: 0, quality: video1080p}
	heads := addVideoHeads(t, file, key, 679, 680)
	tracker.service.clientChan <- viewer("c", "sha", &key, nil, 500, -1)
	tracker.service.clientChan <- viewer("c", "sha", &key, nil, 700, -1)
	heads[0].waitDeleted(t)
	heads[1].assertAliveNow(t)
}

func TestTrackerUnknownPositionSkipsThenApplies(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	file := addFile(t, service, "sha")
	key := VideoKey{idx: 0, quality: video1080p}
	heads := addVideoHeads(t, file, key, 100, 600)
	tracker.service.clientChan <- viewer("u", "sha", &key, nil, -1, -1)
	tracker.service.clientChan <- viewer("w", "sha", &key, nil, 100, -1)
	tracker.service.clientChan <- viewer("w", "sha", &key, nil, 400, -1)
	heads[0].assertAlive(t)
	heads[1].assertAliveNow(t)
	tracker.service.clientChan <- viewer("u", "sha", &key, nil, 400, -1)
	tracker.service.clientChan <- viewer("w", "sha", &key, nil, 600, -1)
	heads[0].waitDeleted(t)
	heads[1].assertAliveNow(t)
}

func TestTrackerSwitchFileKillsOldHeads(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	fileA := addFile(t, service, "a")
	addFile(t, service, "b")
	video := VideoKey{idx: 0, quality: video1080p}
	audio := AudioKey{idx: 0, quality: audio192k}
	headVideo := addVideoHeads(t, fileA, video, 10)[0]
	headAudio := addAudioHeads(t, fileA, audio, 10)[0]
	tracker.service.clientChan <- viewer("c", "a", &video, &audio, 10, 10)
	tracker.service.clientChan <- viewer("c", "b", &video, &audio, 10, 10)
	headVideo.waitDeleted(t)
	headAudio.waitDeleted(t)
	if _, ok := service.streams.Get("a"); !ok {
		t.Fatal("old stream was removed before retention")
	}
}

func TestTrackerIdleTimeout(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	tracker.inactiveTime = 20 * time.Millisecond
	file := addFile(t, service, "sha")
	key := VideoKey{idx: 0, quality: video1080p}
	head := addVideoHeads(t, file, key, 10)[0]
	info := viewer("c", "sha", &key, nil, 10, -1)
	tracker.clients[info.client] = info
	tracker.visitDate[info.client] = time.Now().Add(-time.Minute)
	go tracker.start()
	head.waitDeleted(t)
	if _, ok := service.streams.Get("sha"); !ok {
		t.Fatal("stream removed before retention")
	}
}

func TestTrackerPurgeKillsUnusedQuality(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	tracker.inactiveTime = 20 * time.Millisecond
	file := addFile(t, service, "sha")
	oldKey := VideoKey{idx: 0, quality: video1080p}
	keepKey := VideoKey{idx: 0, quality: video720p}
	old := addVideoHeads(t, file, oldKey, 10)[0]
	keep := addVideoHeads(t, file, keepKey, 10)[0]
	stale := viewer("old", "sha", &oldKey, nil, 10, -1)
	active := viewer("keep", "sha", &keepKey, nil, 10, -1)
	tracker.clients[stale.client] = stale
	tracker.clients[active.client] = active
	tracker.visitDate[stale.client] = time.Now().Add(-time.Hour)
	// 扫描时刻刚上报的观众已经和闲置阈值一样旧。活跃观众记到扫描之后，同一次扫描不会清掉。
	tracker.visitDate[active.client] = time.Now().Add(time.Hour)
	go tracker.start()
	old.waitDeleted(t)
	keep.assertAlive(t)
}

func TestTrackerRetentionDeletesStream(t *testing.T) {
	service := testService()
	file := addFile(t, service, "a")
	addFile(t, service, "b")
	key := VideoKey{idx: 0, quality: video1080p}
	addVideoHeads(t, file, key, 10)
	tracker := testTracker(service)
	go tracker.start()
	tracker.retention = 80 * time.Millisecond
	done := make(chan struct{})
	tracker.testAfterDestroy = func(sha string) {
		if sha != "a" {
			return
		}
		if _, ok := tracker.lastUsage[sha]; ok {
			t.Errorf("lastUsage remains")
		}
		if _, ok := service.streams.Get(sha); ok {
			t.Errorf("stream remains")
		}
		close(done)
	}
	tracker.service.clientChan <- viewer("c", "a", &key, nil, 10, -1)
	tracker.service.clientChan <- viewer("c", "b", &key, nil, 10, -1)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retention did not elapse")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, err := os.Stat(file.out)
		if os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("transcode directory remains")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTrackerRetentionSkipsWhenUsedAgain(t *testing.T) {
	service := testService()
	fileA := addFile(t, service, "a")
	fileB := addFile(t, service, "b")
	key := VideoKey{idx: 0, quality: video1080p}
	headA := addVideoHeads(t, fileA, key, 10)[0]
	headB := addVideoHeads(t, fileB, key, 10)[0]
	tracker := testTracker(service)
	done := make(chan struct{})
	tracker.testAfterDestroy = func(sha string) {
		if sha != "a" {
			return
		}
		if _, ok := tracker.lastUsage[sha]; !ok {
			t.Errorf("lastUsage cleared")
		}
		if _, ok := service.streams.Get(sha); !ok {
			t.Errorf("stream removed")
		}
		close(done)
	}
	go tracker.start()
	tracker.service.clientChan <- viewer("c", "a", &key, nil, 10, -1)
	tracker.service.clientChan <- viewer("c", "b", &key, nil, 10, -1)
	headA.waitDeleted(t)
	tracker.service.clientChan <- viewer("c", "a", &key, nil, 10, -1)
	headB.waitDeleted(t)
	tracker.deletedStream <- "a"
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retention callback missing")
	}
	if _, err := os.Stat(fileA.out); err != nil {
		t.Fatal(err)
	}
}

func TestTrackDropsWhenChannelFull(t *testing.T) {
	service := &PlaybackService{clientChan: make(chan ClientInfo, 1)}
	service.clientChan <- ClientInfo{client: "full"}
	started := time.Now()
	service.track(ClientInfo{client: "next", sha: "sha"})
	if time.Since(started) > 100*time.Millisecond {
		t.Fatal("track blocked on a full channel")
	}
}

func TestNewPlaybackServiceClearsTranscodeDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dir, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "segment"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	service, err := NewPlaybackService(nil, nil, nil, dir, config.PlaybackHwAccelConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if service == nil || service.tracker == nil {
		t.Fatal("playback service was not started")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("transcode dir still has %d entries", len(entries))
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatal("transcode dir was removed")
	}
}

func TestNewFileStreamIsolatesOutputDirectory(t *testing.T) {
	service := &PlaybackService{transcodeDir: t.TempDir()}
	first := service.newFileStream(context.Background(), "movies", "demo/a.mkv", "abc")
	second := service.newFileStream(context.Background(), "movies", "demo/a.mkv", "abc")
	if first.out == second.out {
		t.Fatal("file streams share an output directory")
	}
	for _, out := range []string{first.out, second.out} {
		if filepath.Dir(out) != service.transcodeDir {
			t.Fatalf("out = %s", out)
		}
		if !strings.HasPrefix(filepath.Base(out), "abc-") {
			t.Fatalf("out = %s", out)
		}
	}
}

func TestTrackerLaterReportKeepsUserID(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	go tracker.start()
	key := VideoKey{idx: 0, quality: video1080p}
	first := viewer("c", "sha", &key, nil, 10, -1)
	first.userID = 7
	other := viewer("d", "sha", &key, nil, 4, -1)
	other.userID = 3
	tracker.service.clientChan <- first
	tracker.service.clientChan <- other
	tracker.service.clientChan <- viewer("c", "sha", &key, nil, 20, -1)

	deadline := time.Now().Add(2 * time.Second)
	var snap map[string]ClientInfo
	for {
		snap = tracker.SnapshotClients()
		info := snap["c"]
		if info.userID == 7 && info.vhead == 20 && snap["d"].userID == 3 && len(snap) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("clients = %+v", snap)
		}
		time.Sleep(10 * time.Millisecond)
	}
	info := snap["c"]
	info.userID = 0
	snap["c"] = info
	if tracker.SnapshotClients()["c"].userID != 7 {
		t.Fatal("snapshot shares the tracker map")
	}
}
