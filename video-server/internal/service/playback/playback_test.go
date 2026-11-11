package playback

import (
	"testing"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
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
	wantSubtitleLink := "/api/videos/playback/subtitle/0.ass?collection=%E7%94%B5%E5%BD%B1&path=demo%2Fa.mkv&sha=" + aggregate.Info.SHA
	if *result.Subtitles[0].Link != wantSubtitleLink {
		t.Fatalf("subtitle link = %q", *result.Subtitles[0].Link)
	}
	wantFontLink := "/api/videos/playback/attachment/Arial.ttf?collection=%E7%94%B5%E5%BD%B1&path=demo%2Fa.mkv&sha=" + aggregate.Info.SHA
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
