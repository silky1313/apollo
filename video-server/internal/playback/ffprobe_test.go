package playback

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRetrivMediaInfoAggregate(t *testing.T) {
	ffprobe := filepath.Join(t.TempDir(), "ffprobe")
	script := `#!/bin/sh
cat <<'JSON'
{
  "streams": [
    {"index":0,"codec_name":"mjpeg","codec_type":"video","disposition":{"attached_pic":1}},
    {"index":1,"codec_name":"ass","codec_type":"subtitle","tags":{"language":"zho","title":"中文"},"disposition":{"default":1,"forced":1,"hearing_impaired":1}},
    {"index":2,"codec_name":"h264","codec_type":"video","profile":"High","level":40,"width":1920,"height":1080,"tags":{"language":"eng","title":"Main"},"disposition":{"default":1}},
    {"index":3,"codec_name":"aac","codec_type":"audio","profile":"LC","channels":2,"bit_rate":"192000","tags":{"language":"eng"},"disposition":{"default":1}},
    {"index":4,"codec_name":"ttf","codec_type":"attachment","tags":{"filename":"Arial.ttf"}}
  ],
  "format": {
    "format_name":"mov,mp4,m4a,3gp,3g2,mj2",
    "start_time":"1.5",
    "duration":"90.5",
    "size":"12345",
    "bit_rate":"4000000"
  },
  "chapters": [
    {"start_time":"0","end_time":"10.25","tags":{"title":"Opening"}}
  ]
}
JSON
`
	if err := os.WriteFile(ffprobe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(ffprobe)+string(os.PathListSeparator)+os.Getenv("PATH"))

	sourcePath := filepath.Join(t.TempDir(), "movie.mp4")
	aggregate, err := RetrivMediaInfoAggregate(context.Background(), sourcePath, "sha")
	if err != nil {
		t.Fatal(err)
	}

	info := aggregate.Info
	if info.Path != sourcePath || info.SHA != "sha" || info.Extension == nil || *info.Extension != "mp4" {
		t.Fatalf("info identity = %+v", info)
	}
	if info.Size != 12345 || info.Duration != 90.5 || info.VersionInfo != MediaInfoVersion {
		t.Fatalf("info = %+v", info)
	}
	wantMIME := `video/mp4; codecs="mp4a.40.2"`
	if info.MIMECodec == nil || *info.MIMECodec != wantMIME {
		t.Fatalf("mime codec = %v, want %q", info.MIMECodec, wantMIME)
	}
	if len(info.Fonts) != 1 || info.Fonts[0] != "Arial.ttf" {
		t.Fatalf("fonts = %v", info.Fonts)
	}

	if len(aggregate.Videos) != 2 || aggregate.Videos[0].Index != 0 {
		t.Fatalf("videos = %+v", aggregate.Videos)
	}
	video := aggregate.Videos[1]
	if video.Index != 1 || video.Bitrate != 4000000 {
		t.Fatalf("video = %+v", video)
	}
	if video.Language == nil || *video.Language != "en" {
		t.Fatalf("video language = %v", video.Language)
	}

	if len(aggregate.Audios) != 1 || aggregate.Audios[0].Index != 0 ||
		aggregate.Audios[0].Bitrate != 192000 {
		t.Fatalf("audios = %+v", aggregate.Audios)
	}
	if len(aggregate.Subtitles) != 1 || aggregate.Subtitles[0].Index != 0 ||
		aggregate.Subtitles[0].Extension == nil || *aggregate.Subtitles[0].Extension != "ass" {
		t.Fatalf("subtitles = %+v", aggregate.Subtitles)
	}
	if len(aggregate.Chapters) != 1 || aggregate.Chapters[0].StartMS != 0 ||
		aggregate.Chapters[0].EndMS != 10250 || aggregate.Chapters[0].Type != "intro" {
		t.Fatalf("chapters = %+v", aggregate.Chapters)
	}
}
