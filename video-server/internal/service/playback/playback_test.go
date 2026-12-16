package playback

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
)

func TestMediaInfoResultFromDAO(t *testing.T) {
	title := "Main"
	language := "zh-CN"
	mimeCodec := "hvc1"
	extension := "mkv"
	subtitleExtension := "ass"
	aggregate := &dao.MediaInfoAggregate{
		Info: dao.MediaInfo{
			Path:             "demo/a.mkv",
			SHA:              "0123456789abcdef0123456789abcdef01234567",
			Extension:        &extension,
			MIMECodec:        &mimeCodec,
			Size:             123,
			Duration:         90.5,
			Fonts:            []string{"Arial.ttf"},
			VersionInfo:      1,
			VersionExtract:   1,
			VersionKeyframes: 0,
		},
		Videos: []dao.MediaVideo{{
			Index: 0, Title: &title, Language: &language, Codec: "hevc",
			MIMECodec: &mimeCodec, Width: 1920, Height: 1080, Bitrate: 4_000_000,
			IsDefault: true,
		}},
		Audios: []dao.MediaAudio{{
			Index: 0, Language: &language, Codec: "aac", Channels: 2,
			Bitrate: 192_000, IsDefault: true,
		}},
		Subtitles: []dao.MediaSubtitle{{
			Index: 0, Language: &language, Codec: "ass", Extension: &subtitleExtension,
			IsDefault: true,
		}},
		Chapters: []dao.MediaChapter{{
			StartMS: 1500, EndMS: 3000, Name: "Opening", Type: "intro",
		}},
	}

	result, err := mediaInfoResultFromDAO(aggregate, "电影")
	if err != nil {
		t.Fatal(err)
	}
	if result.Collection != "电影" || result.Path != aggregate.Info.Path || result.SHA != aggregate.Info.SHA {
		t.Fatalf("identity = %+v", result)
	}
	if len(result.Videos) != 1 || result.Videos[0].Width != 1920 || len(result.Audios) != 1 {
		t.Fatalf("tracks = videos:%+v audios:%+v", result.Videos, result.Audios)
	}
	if len(result.Subtitles) != 1 || result.Subtitles[0].Link == nil {
		t.Fatalf("subtitles = %+v", result.Subtitles)
	}
	wantSubtitleLink := "/api/videos/playback/subtitle/0.ass?collection=%E7%94%B5%E5%BD%B1&path=demo%2Fa.mkv"
	if *result.Subtitles[0].Link != wantSubtitleLink {
		t.Fatalf("subtitle link = %q", *result.Subtitles[0].Link)
	}
	wantFontLink := "/api/videos/playback/attachment/Arial.ttf?collection=%E7%94%B5%E5%BD%B1&path=demo%2Fa.mkv"
	if len(result.Fonts) != 1 || result.Fonts[0] != wantFontLink {
		t.Fatalf("fonts = %v", result.Fonts)
	}
	if len(result.Chapters) != 1 ||
		result.Chapters[0].StartTime != 1.5 ||
		result.Chapters[0].EndTime != 3 ||
		result.Chapters[0].Type != dto.MediaChapterIntro {
		t.Fatalf("chapters = %+v", result.Chapters)
	}
}

func TestMediaInfoResultFromDAORejectsInvalidChapterType(t *testing.T) {
	_, err := mediaInfoResultFromDAO(&dao.MediaInfoAggregate{
		Chapters: []dao.MediaChapter{{
			Type: "unknown",
		}},
	}, "电影")
	if err == nil {
		t.Fatal("expected invalid chapter type error")
	}
}

func TestListRunningStreams(t *testing.T) {
	service := testService()
	tracker := testTracker(service)
	service.tracker = tracker
	go tracker.start()

	videoKey := VideoKey{idx: 0, quality: video1080p}
	audioKey := AudioKey{idx: 1, quality: audio192k}
	movie := newStatusFile("movies", "z/movie.mkv", "sha-movie", 100)
	addStatusVideo(movie, videoKey, []float64{0, 10, 20, 30, 40}, []int{0, 1},
		DeletedHead,
		Head{segment: 3, end: 6, command: &exec.Cmd{}},
	)
	addStatusAudio(movie, audioKey, []float64{0, 5, 99})
	movie.videos.Set(VideoKey{idx: 9, quality: video720p}, &VideoStream{})
	movie.audios.Set(AudioKey{idx: 3, quality: audio128k}, &AudioStream{})

	shows := newStatusFile("shows", "a.mkv", "sha-shows", 10)
	empty := newStatusFile("aaa", "empty.mkv", "sha-empty", 1)
	service.streams.Set(movie.Info.SHA, movie)
	service.streams.Set(shows.Info.SHA, shows)
	service.streams.Set(empty.Info.SHA, empty)
	service.streams.Set("nil", nil)

	service.clientChan <- ClientInfo{
		client: "b", userID: 2, sha: "sha-movie",
		video: &videoKey, audio: &audioKey, vhead: 2, ahead: 2,
	}
	service.clientChan <- ClientInfo{
		client: "a", userID: 2, sha: "sha-movie",
		video: &videoKey, audio: &audioKey, vhead: -1, ahead: 1,
	}
	service.clientChan <- ClientInfo{
		client: "c", userID: 1, sha: "sha-movie", vhead: -1, ahead: -1,
	}
	service.clientChan <- ClientInfo{client: "s", userID: 9, sha: "sha-shows", vhead: -1, ahead: -1}
	waitClients(t, tracker, 4)

	got := service.ListRunningStreams()
	if len(got) != 2 {
		t.Fatalf("streams = %+v", got)
	}
	if got[0].Name != "movie.mkv" || got[0].Collection != "movies" || got[0].Path != "z/movie.mkv" || got[0].Duration != 100 {
		t.Fatalf("movie = %+v", got[0])
	}
	if got[1].Name != "a.mkv" || got[1].Collection != "shows" || got[1].Path != "a.mkv" || got[1].Duration != 10 {
		t.Fatalf("shows = %+v", got[1])
	}
	if len(got[1].Videos) != 0 || len(got[1].Audios) != 0 || len(got[1].Viewers) != 1 || got[1].Viewers[0].UserID != 9 {
		t.Fatalf("shows viewers = %+v", got[1])
	}

	if len(got[0].Videos) != 1 || got[0].Videos[0].Index != 0 || got[0].Videos[0].Quality != "1080p" || len(got[0].Videos[0].Heads) != 2 {
		t.Fatalf("videos = %+v", got[0].Videos)
	}
	cached := got[0].Videos[0].Heads[0]
	running := got[0].Videos[0].Heads[1]
	if cached.Start != 0 || cached.End != 10 || cached.StartHead != 0 || cached.EndHead != 2 || cached.IsRunning {
		t.Fatalf("cached = %+v", cached)
	}
	if running.Start != 30 || running.End != 100 || running.StartHead != 3 || running.EndHead != 6 || !running.IsRunning {
		t.Fatalf("running = %+v", running)
	}
	if len(got[0].Audios) != 1 || got[0].Audios[0].Index != 1 || got[0].Audios[0].Quality != "192k" || len(got[0].Audios[0].Heads) != 0 {
		t.Fatalf("audios = %+v", got[0].Audios)
	}

	viewers := got[0].Viewers
	if len(viewers) != 3 || viewers[0].ClientID != "c" || viewers[1].ClientID != "a" || viewers[2].ClientID != "b" {
		t.Fatalf("viewers = %+v", viewers)
	}
	if viewers[0].UserID != 1 || viewers[0].Username != "" || viewers[0].Progress != nil || viewers[0].Video != nil || viewers[0].Audio != nil {
		t.Fatalf("viewer = %+v", viewers[0])
	}
	if viewers[1].UserID != 2 || progressSeconds(t, viewers[1].Progress) != 5 || viewers[1].Video == nil || viewers[1].Video.Head != -1 {
		t.Fatalf("viewer = %+v", viewers[1])
	}
	if viewers[2].UserID != 2 || progressSeconds(t, viewers[2].Progress) != 20 {
		t.Fatalf("viewer = %+v progress", viewers[2])
	}
	if viewers[2].Video == nil || viewers[2].Video.Index != 0 || viewers[2].Video.Quality != "1080p" || viewers[2].Video.Head != 2 {
		t.Fatalf("video track = %+v", viewers[2].Video)
	}
	if viewers[2].Audio == nil || viewers[2].Audio.Index != 1 || viewers[2].Audio.Quality != "192k" || viewers[2].Audio.Head != 2 {
		t.Fatalf("audio track = %+v", viewers[2].Audio)
	}

	body, err := json.Marshal(viewers[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "userId") || !strings.Contains(string(body), `"username":""`) {
		t.Fatalf("viewer json = %s", body)
	}
}

func newStatusFile(collection, rel, sha string, duration float64) *FileStream {
	return &FileStream{
		Info: &dto.MediaInfoResult{
			Collection: collection,
			Path:       rel,
			SHA:        sha,
			Duration:   duration,
		},
		videos: cmap.New[VideoKey, *VideoStream](),
		audios: cmap.New[AudioKey, *AudioStream](),
	}
}

func addStatusVideo(file *FileStream, key VideoKey, times []float64, ready []int, heads ...Head) {
	stream := &VideoStream{
		video:   &dto.MediaVideoResult{Index: key.idx},
		quality: key.quality,
	}
	stream.file = file
	stream.keyframes = statusKeyframes(times)
	stream.segments = statusSegments(len(times), ready)
	stream.heads = heads
	file.videos.Set(key, stream)
}

func addStatusAudio(file *FileStream, key AudioKey, times []float64) {
	stream := &AudioStream{
		audio:   &dto.MediaAudioResult{Index: key.idx},
		quality: key.quality,
	}
	stream.file = file
	stream.keyframes = statusKeyframes(times)
	stream.segments = statusSegments(len(times), nil)
	file.audios.Set(key, stream)
}

func statusKeyframes(times []float64) *dto.Keyframe {
	return &dto.Keyframe{Keyframes: append([]float64(nil), times...), IsDone: true, Info: &dto.KeyframeInfo{}}
}

func statusSegments(n int, ready []int) []Segment {
	segments := make([]Segment, n)
	open := make(map[int]struct{}, len(ready))
	for _, index := range ready {
		open[index] = struct{}{}
	}
	for i := range segments {
		segments[i].channel = make(chan struct{})
		if _, ok := open[i]; ok {
			close(segments[i].channel)
		}
	}
	return segments
}

func progressSeconds(t *testing.T, progress *float64) float64 {
	t.Helper()
	if progress == nil {
		t.Fatal("progress is nil")
	}
	return *progress
}

func waitClients(t *testing.T, tracker *Tracker, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if len(tracker.SnapshotClients()) == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("clients = %d", len(tracker.SnapshotClients()))
		}
		time.Sleep(10 * time.Millisecond)
	}
}
