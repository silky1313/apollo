package playback

import (
	"context"
	"fmt"
	"math"
	"mime"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"golang.org/x/text/language"
	ffprobe "gopkg.in/vansante/go-ffprobe.v2"
)

const (
	mediaInfoVersion = 1
	probeTimeout     = 30 * time.Second
)

// 只解析这四种字幕轨
var subtitleExtensions = map[string]string{
	"subrip":            "srt",
	"ass":               "ass",
	"vtt":               "vtt",
	"hdmv_pgs_subtitle": "sup",
}

var chapterTypePatterns = []struct {
	chapterType string
	pattern     *regexp.Regexp
}{
	{chapterType: "recap", pattern: regexp.MustCompile(`(?i)\b(re?cap|sum+ary|prev(ious(ly)?)?|(last|earlier)(\b\w+)?|catch\bup)\b`)},
	{chapterType: "intro", pattern: regexp.MustCompile(`(?i)\b(intro|introduction|op|opening)\b`)},
	{chapterType: "credits", pattern: regexp.MustCompile(`(?i)\b(credits?|ed|ending|outro)\b`)},
	{chapterType: "preview", pattern: regexp.MustCompile(`(?i)\b(preview|pv|sneak\b?peek|coming\b?(up|soon)|next\b+(time|on|episode)|extra|teaser|trailer)\b`)},
}

func retrivMediaInfoAggregate(
	ctx context.Context,
	sourcePath,
	sha string,
) (*dao.MediaInfoAggregate, error) {
	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
	defer cancel()

	probe, err := ffprobe.ProbeURL(probeCtx, sourcePath)
	if err != nil {
		return nil, fmt.Errorf("probe media %q: %w", sourcePath, err)
	}

	extension := strings.TrimPrefix(filepath.Ext(sourcePath), ".")
	videos := mapStreams(
		probe.Streams,
		ffprobe.StreamVideo,
		func(stream *ffprobe.Stream, index int) dao.MediaVideo {
			return dao.MediaVideo{
				Index:     index,
				Title:     streamTitle(stream),
				Language:  streamLanguage(stream),
				Codec:     stream.CodecName,
				MIMECodec: streamMIMECodec(stream),
				Width:     stream.Width,
				Height:    stream.Height,
				Bitrate:   parseInt(stream.BitRate, parseInt(probe.Format.BitRate, 0)),
				IsDefault: stream.Disposition.Default != 0,
			}
		},
	)
	audios := mapStreams(
		probe.Streams,
		ffprobe.StreamAudio,
		func(stream *ffprobe.Stream, index int) dao.MediaAudio {
			return dao.MediaAudio{
				Index:     index,
				Title:     streamTitle(stream),
				Language:  streamLanguage(stream),
				Codec:     stream.CodecName,
				MIMECodec: streamMIMECodec(stream),
				Channels:  stream.Channels,
				Bitrate:   parseInt(stream.BitRate, 0),
				IsDefault: stream.Disposition.Default != 0,
			}
		},
	)
	subtitles := mapStreams(
		probe.Streams,
		ffprobe.StreamSubtitle,
		func(stream *ffprobe.Stream, index int) dao.MediaSubtitle {
			return dao.MediaSubtitle{
				Index:             index,
				Title:             streamTitle(stream),
				Language:          streamLanguage(stream),
				Codec:             stream.CodecName,
				Extension:         optionalString(subtitleExtensions[stream.CodecName]),
				IsDefault:         stream.Disposition.Default != 0,
				IsForced:          stream.Disposition.Forced != 0,
				IsHearingImpaired: stream.Disposition.HearingImpaired != 0,
			}
		},
	)
	fonts := mapStreams(
		probe.Streams,
		ffprobe.StreamAttachment,
		func(stream *ffprobe.Stream, _ int) string {
			name, _ := stream.TagList.GetString("filename")
			return name
		},
	)
	aggregate := &dao.MediaInfoAggregate{
		Info: dao.MediaInfo{
			Path:             sourcePath,
			SHA:              sha,
			Extension:        optionalString(extension),
			Size:             parseInt64(probe.Format.Size),
			Duration:         probe.Format.DurationSeconds,
			Container:        optionalString(probe.Format.FormatName),
			Fonts:            fonts,
			VersionInfo:      mediaInfoVersion,
			VersionExtract:   0,
			VersionKeyframes: 0,
		},
		Videos:    videos,
		Audios:    audios,
		Subtitles: subtitles,
		Chapters:  probeChapters(probe.Chapters),
	}

	aggregate.Info.MIMECodec = mediaMIMECodec(
		extension,
		aggregate.Videos,
		aggregate.Audios,
	)
	return aggregate, nil
}

func mapStreams[T any](
	streams []*ffprobe.Stream,
	streamType ffprobe.StreamType,
	mapper func(*ffprobe.Stream, int) T,
) []T {
	result := make([]T, 0)
	for _, stream := range streams {
		if stream == nil || stream.CodecType != string(streamType) {
			continue
		}
		result = append(result, mapper(stream, len(result)))
	}
	return result
}

func probeChapters(chapters []*ffprobe.Chapter) []dao.MediaChapter {
	result := make([]dao.MediaChapter, 0, len(chapters))
	starts := make(map[int]struct{}, len(chapters))
	for _, chapter := range chapters {
		if chapter == nil {
			continue
		}
		startMS := int(math.Round(chapter.StartTimeSeconds * 1000))
		if _, exists := starts[startMS]; exists {
			continue
		}
		starts[startMS] = struct{}{}
		name := chapter.Title()
		result = append(result, dao.MediaChapter{
			StartMS: startMS,
			EndMS:   int(math.Round(chapter.EndTimeSeconds * 1000)),
			Name:    name,
			Type:    chapterType(name),
		})
	}
	return result
}

func chapterType(name string) string {
	for _, matcher := range chapterTypePatterns {
		if matcher.pattern.MatchString(name) {
			return matcher.chapterType
		}
	}
	return "content"
}

func streamTitle(stream *ffprobe.Stream) *string {
	title, _ := stream.TagList.GetString("title")
	return optionalString(title)
}

func streamLanguage(stream *ffprobe.Stream) *string {
	value, _ := stream.TagList.GetString("language")
	tag, err := language.Parse(value)
	if err != nil || tag.String() == "und" {
		return nil
	}
	return optionalString(tag.String())
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func parseInt(value string, fallback int) int {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return int(parsed)
}

func parseInt64(value string) int64 {
	parsed, _ := strconv.ParseInt(value, 10, 64)
	return parsed
}

func mediaMIMECodec(
	extension string,
	videos []dao.MediaVideo,
	audios []dao.MediaAudio,
) *string {
	container := mime.TypeByExtension("." + extension)
	if container == "" {
		return nil
	}
	codecs := make([]string, 0, 2)
	if len(videos) > 0 && videos[0].MIMECodec != nil {
		codecs = append(codecs, *videos[0].MIMECodec)
	}
	if len(audios) > 0 && audios[0].MIMECodec != nil {
		codecs = append(codecs, *audios[0].MIMECodec)
	}
	if len(codecs) == 0 {
		return &container
	}
	value := fmt.Sprintf(`%s; codecs="%s"`, container, strings.Join(codecs, ", "))
	return &value
}

func streamMIMECodec(stream *ffprobe.Stream) *string {
	var value string
	switch stream.CodecName {
	case "h264":
		value = "avc1"
		switch strings.ToLower(stream.Profile) {
		case "high":
			value += ".6400"
		case "main":
			value += ".4D40"
		case "baseline":
			value += ".42E0"
		default:
			value += ".4240"
		}
		value += fmt.Sprintf("%02x", stream.Level)
	case "h265", "hevc":
		value = "hvc1"
		if strings.EqualFold(stream.Profile, "main 10") {
			value += ".2.4"
		} else {
			value += ".1.4"
		}
		value += fmt.Sprintf(".L%d.B0", stream.Level)
	case "av1":
		value = "av01"
		switch strings.ToLower(stream.Profile) {
		case "main":
			value += ".0"
		case "high":
			value += ".1"
		case "professional":
			value += ".2"
		}
		bitDepth := parseInt(stream.BitsPerRawSample, 8)
		if bitDepth != 8 && bitDepth != 10 && bitDepth != 12 {
			bitDepth = 8
		}
		value += fmt.Sprintf(".%02dM.%02d", stream.Level, bitDepth)
	case "aac":
		if strings.EqualFold(stream.Profile, "he") {
			value = "mp4a.40.5"
		} else {
			value = "mp4a.40.2"
		}
	case "mp3":
		value = "mp4a.40.34"
	case "opus":
		value = "Opus"
	case "ac3":
		value = "ac-3"
	case "eac3":
		value = "ec-3"
	case "flac":
		value = "fLaC"
	case "alac":
		value = "alac"
	case "dts":
		value = "dts"
		switch strings.ToLower(stream.Profile) {
		case "dts-hd hra":
			value += "h"
		case "dts-hd ma":
			value += "l"
		case "dts-hd ma + dts:x", "dts-hd ma + dts-hd imax":
			value += "x"
		case "dts express":
			value += "e"
		default:
			value += "c"
		}
	default:
		return nil
	}
	return &value
}
