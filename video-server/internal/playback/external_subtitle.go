package playback

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/language"
)

type ExternalSubtitle struct {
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

func SearchExternalSubtitles(sourcePath string) ([]ExternalSubtitle, error) {
	dir := filepath.Dir(sourcePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	basePath := strings.TrimSuffix(sourcePath, filepath.Ext(sourcePath))
	result := make([]ExternalSubtitle, 0)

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
			subtitle := ExternalSubtitle{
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
