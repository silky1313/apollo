package playback

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/store"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
	"github.com/sirupsen/logrus"
)

type videoMetadata struct {
	lock          runlock.RunLock[string, *dao.MediaInfoAggregate]
	extractLock   runlock.RunLock[string, any]
	metadataStore store.StorageBackend
}

func newVideoMetadata(metadataStore store.StorageBackend) *videoMetadata {
	return &videoMetadata{
		lock:          runlock.NewRunLock[string, *dao.MediaInfoAggregate](),
		extractLock:   runlock.NewRunLock[string, any](),
		metadataStore: metadataStore,
	}
}

func (s *videoMetadata) probeMediaInfoAggregate(ctx context.Context, sourcePath, sha string) (*dao.MediaInfoAggregate, error) {
	get_running, set := s.lock.Start(sha)
	if get_running != nil {
		ret, err := get_running()
		return cloneMediaInfoAggregate(ret), err
	}

	ret, err := retrivMediaInfoAggregate(ctx, sourcePath, sha)
	if err != nil {
		return set(nil, err)
	}

	ret, err = set(ret, nil)
	return cloneMediaInfoAggregate(ret), err
}

func cloneMediaInfoAggregate(source *dao.MediaInfoAggregate) *dao.MediaInfoAggregate {
	if source == nil {
		return nil
	}
	cloned := *source
	cloned.Info.Fonts = append([]string{}, source.Info.Fonts...)
	cloned.Videos = append([]dao.MediaVideo(nil), source.Videos...)
	cloned.Audios = append([]dao.MediaAudio(nil), source.Audios...)
	cloned.Subtitles = append([]dao.MediaSubtitle(nil), source.Subtitles...)
	cloned.Chapters = append([]dao.MediaChapter(nil), source.Chapters...)
	return &cloned
}

func (s *videoMetadata) extractSubs(
	ctx context.Context,
	sourcePath string,
	info *dao.MediaInfoAggregate,
) (res any, err error) {
	get_running, set := s.extractLock.Start(info.Info.SHA)
	if get_running != nil {
		return get_running()
	}
	defer func() {
		if r := recover(); r != nil {
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"path":  sourcePath,
				"panic": r,
				"stack": string(debug.Stack()),
			}).Error("recovered from panic while extracting subtitles")
			res, err = set(nil, fmt.Errorf("panic while extracting subtitles: %v", r))
		}
	}()

	err = s.extractSubtitleFiles(ctx, sourcePath, info)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).WithField("path", sourcePath).
			Error("couldn't extract subtitles")
		return set(nil, err)
	}

	return set(nil, err)
}

func (s *videoMetadata) extractSubtitleFiles(
	ctx context.Context,
	sourcePath string,
	info *dao.MediaInfoAggregate,
) error {
	if s.metadataStore == nil {
		return errors.New("metadata store is not set")
	}

	hasSupportedSubtitle := false
	for _, subtitle := range info.Subtitles {
		if subtitle.Extension != nil && safeExtension(*subtitle.Extension) {
			hasSupportedSubtitle = true
			break
		}
	}
	if !hasSupportedSubtitle {
		return nil
	}

	workDir, err := os.MkdirTemp("", "apollo-extract-"+info.Info.SHA+"-")
	if err != nil {
		return fmt.Errorf("create extraction directory: %w", err)
	}
	defer os.RemoveAll(workDir)

	attachmentDir := filepath.Join(workDir, "att")
	subtitleDir := filepath.Join(workDir, "sub")
	if err := os.MkdirAll(attachmentDir, 0o770); err != nil {
		return fmt.Errorf("create attachment directory: %w", err)
	}
	if err := os.MkdirAll(subtitleDir, 0o770); err != nil {
		return fmt.Errorf("create subtitle directory: %w", err)
	}

	args := []string{"-y"}
	for index, name := range info.Info.Fonts {
		if !safeFileName(name) {
			logrus.WithContext(ctx).WithFields(logrus.Fields{
				"path": sourcePath,
				"name": name,
			}).Warn("skipping attachment with unsafe name")
			continue
		}
		args = append(
			args,
			fmt.Sprintf("-dump_attachment:t:%d", index),
			filepath.Join(attachmentDir, name),
		)
	}
	args = append(args, "-i", sourcePath)

	for _, subtitle := range info.Subtitles {
		if subtitle.Extension == nil || !safeExtension(*subtitle.Extension) {
			continue
		}
		output := filepath.Join(
			subtitleDir,
			strconv.Itoa(subtitle.Index)+"."+*subtitle.Extension,
		)
		args = append(
			args,
			"-map", fmt.Sprintf("0:s:%d", subtitle.Index),
			"-c:s", "copy",
			output,
		)
	}

	command := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	logrus.WithContext(ctx).WithField("command", command.String()).
		Info("starting subtitle and attachment extraction")
	if err := command.Run(); err != nil {
		return fmt.Errorf("ffmpeg extract: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	for _, subtitle := range info.Subtitles {
		if subtitle.Extension == nil || *subtitle.Extension != "ass" {
			continue
		}
		subtitlePath := filepath.Join(
			subtitleDir,
			strconv.Itoa(subtitle.Index)+"."+*subtitle.Extension,
		)
		data, err := os.ReadFile(subtitlePath)
		if err != nil {
			return fmt.Errorf("read extracted subtitle %q: %w", subtitlePath, err)
		}
		if bytes.IndexByte(data, 0) == -1 {
			continue
		}
		if err := os.WriteFile(subtitlePath, bytes.ReplaceAll(data, []byte{0}, nil), 0o660); err != nil {
			return fmt.Errorf("write extracted subtitle %q: %w", subtitlePath, err)
		}
	}

	if err := store.SaveFilesToBackend(ctx, s.metadataStore, workDir, info.Info.SHA); err != nil {
		return fmt.Errorf("save extracted media files: %w", err)
	}
	logrus.WithContext(ctx).WithField("path", sourcePath).
		Info("subtitle and attachment extraction finished")
	return nil
}

func safeFileName(name string) bool {
	return name != "" &&
		name != "." &&
		name != ".." &&
		name == filepath.Base(name) &&
		!strings.ContainsAny(name, `/\`)
}

func safeExtension(extension string) bool {
	switch extension {
	case "srt", "ass", "vtt", "sup":
		return true
	default:
		return false
	}
}
