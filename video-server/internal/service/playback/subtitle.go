package playback

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/asticode/go-astisub"
	"github.com/sirupsen/logrus"
	"golang.org/x/text/language"
)

type externalSubtitle struct {
	Name              string
	Title             *string
	Language          *string
	Codec             string
	Extension         string
	IsDefault         bool
	IsForced          bool
	IsHearingImpaired bool
}

var externalSubtitleSeparator = regexp.MustCompile(`[\s.]+`)

func searchExternalSubtitles(sourcePath string) ([]externalSubtitle, error) {
	dir := filepath.Dir(sourcePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	basePath := strings.TrimSuffix(sourcePath, filepath.Ext(sourcePath))
	result := make([]externalSubtitle, 0)

outer:
	for _, entry := range entries {
		match := filepath.Join(dir, entry.Name())
		if entry.IsDir() || !strings.HasPrefix(match, basePath) {
			continue
		}

		extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(match)), ".")
		for codec, supportedExtension := range subtitleExtensions {
			if extension != supportedExtension {
				continue
			}
			subtitle := externalSubtitle{
				Name:      entry.Name(),
				Codec:     codec,
				Extension: extension,
			}

			flagsText := strings.ToLower(
				strings.TrimSuffix(match[len(basePath):], filepath.Ext(match)),
			)
			flags := externalSubtitleSeparator.Split(flagsText, -1)
			hiCount := 0
			for _, flag := range flags {
				switch flag {
				case "":
				case "default":
					subtitle.IsDefault = true
				case "forced":
					subtitle.IsForced = true
				case "hi":
					hiCount++
					subtitle.IsHearingImpaired = true
				case "sdh", "cc":
					subtitle.IsHearingImpaired = true
				default:
					tag, err := language.Parse(flag)
					if err == nil && tag.String() != "und" {
						value := tag.String()
						subtitle.Language = &value
					} else {
						subtitle.Title = &flag
					}
				}
			}
			if subtitle.Language == nil && hiCount > 0 {
				value := language.Hindi.String()
				subtitle.Language = &value
				if hiCount == 1 {
					subtitle.IsHearingImpaired = false
				}
			}
			result = append(result, subtitle)
			continue outer
		}
	}
	return result, nil
}

var SubtitleExtensions = map[string]string{
	"subrip":            "srt",
	"ass":               "ass",
	"ssa":               "ssa",
	"vtt":               "vtt",
	"hdmv_pgs_subtitle": "sup",
}

// isSubtitleFile reports whether the path has a known subtitle extension.
func isSubtitleFile(path string) bool {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	for _, subExt := range SubtitleExtensions {
		if ext == subExt {
			return true
		}
	}
	return false
}

// format是字幕原格式
// stream是字幕原始流
// outFmt是输出格式
// out是输出流
func ConvertSubtitle(
	ctx context.Context,
	format string,
	stream io.ReadCloser,
	outFmt string,
	out io.WriteCloser,
) error {
	var s *astisub.Subtitles
	var err error

	switch format {
	case ".srt":
		s, err = astisub.ReadFromSRT(stream)
	case ".ssa", ".ass":
		s, err = astisub.ReadFromSSA(stream)
	case ".stl":
		s, err = astisub.ReadFromSTL(stream, astisub.STLOptions{})
	case ".ts":
		s, err = astisub.ReadFromTeletext(stream, astisub.TeletextOptions{})
	case ".ttml":
		s, err = astisub.ReadFromTTML(stream)
	case ".vtt":
		s, err = astisub.ReadFromWebVTT(stream)
	default:
		err = astisub.ErrInvalidExtension
	}
	if err != nil {
		return err
	}
	if len(s.Items) == 0 {
		return astisub.ErrNoSubtitlesToWrite
	}

	var convert func(io.Writer) error
	switch outFmt {
	case ".srt":
		convert = s.WriteToSRT
	case ".ssa", ".ass":
		convert = s.WriteToSSA
	case ".stl":
		convert = s.WriteToSTL
	case ".ttml":
		convert = func(out io.Writer) error { return s.WriteToTTML(out) }
	case ".vtt":
		convert = s.WriteToWebVTT
	default:
		return astisub.ErrInvalidExtension
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				logrus.WithContext(ctx).WithFields(logrus.Fields{
					"panic": r,
					"stack": string(debug.Stack()),
				}).Error("recovered from panic in subtitle conversion")
			}
		}()
		convert(out)
		out.Close()
	}()
	return nil
}
