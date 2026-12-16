package playback

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	filePath "path/filepath"
	"sort"
	"strings"

	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/store"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/silky1313/apollo/video-server/pkg/runlock"
	"github.com/sirupsen/logrus"
)

const (
	infoVersion      = 1
	extractVersion   = 1
	keyframesVersion = 1
)

type PlaybackService struct {
	videoCollections *dao.VideoCollectionRepository
	mediaInfos       *dao.MediaInfoRepository
	videoMetadata    *videoMetadata
	// streams 按 sha 缓存正在播放的文件。sha 变化后是另一条缓存。
	streams cmap.CMap[string, *FileStream]
	// transcodeDir 是分片缓存根目录。每个 FileStream 再用自己的子目录。
	transcodeDir string
	// clientChan 缓冲播放上报。满了就丢，避免请求被 tracker 拖住。
	clientChan chan ClientInfo
	tracker    *Tracker
	// keyframeLock 保证同一个 sha 的同一条视频轨或音轨只有一次提取。
	keyframeLock runlock.RunLock[keyframeKey, *dto.Keyframe]
	hwAccel      hwAccel
}

func NewPlaybackService(
	videoCollections *dao.VideoCollectionRepository,
	mediaInfos *dao.MediaInfoRepository,
	metadataStore store.StorageBackend,
	transcodeDir string,
	hw config.PlaybackHwAccelConfig,
) (*PlaybackService, error) {
	if err := os.MkdirAll(transcodeDir, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(transcodeDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filePath.Join(transcodeDir, entry.Name())); err != nil {
			return nil, err
		}
	}

	accel := newHwAccel(hw)
	logrus.WithField("hwaccel", accel.name).Info("playback hardware acceleration")
	service := &PlaybackService{
		videoCollections: videoCollections,
		mediaInfos:       mediaInfos,
		videoMetadata:    newVideoMetadata(metadataStore),
		streams:          cmap.New[string, *FileStream](),
		keyframeLock:     runlock.NewRunLock[keyframeKey, *dto.Keyframe](),
		transcodeDir:     transcodeDir,
		clientChan:       make(chan ClientInfo, trackerClientChanBuffer),
		hwAccel:          accel,
	}
	service.tracker = NewTracker(service)
	return service, nil
}

func (s *PlaybackService) GetMediaInfo(
	ctx context.Context,
	params dto.GetMediaInfoParams,
) (*dto.MediaInfoResult, error) {
	// 1.获取collection和videoSource
	collection, videoSource, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return nil, err
	}

	// 2.获取MediaInfo
	aggregate, err := s.getMediaInfo(ctx, collection, videoSource)
	if err != nil {
		return nil, err
	}

	// 2.check version是否过期，过期则需要清空 or 更新、
	// 2.1.提取字幕的版本是否过期？
	if aggregate.Info.VersionExtract < extractVersion {
		go func() {
			backgroundCtx := context.WithoutCancel(ctx)
			if err := s.extractSubs(backgroundCtx, collection.Path, videoSource, aggregate); err != nil {
				logrus.WithContext(backgroundCtx).WithError(err).
					WithField("sha", aggregate.Info.SHA).
					Error("couldn't extract subtitles")
			}
		}()
	}
	// 2.2 关键帧版本是否过期？
	if aggregate.Info.VersionKeyframes < keyframesVersion &&
		aggregate.Info.VersionKeyframes != 0 {
		err := dao.Transaction(ctx, func(txCtx context.Context) error {
			if err := s.mediaInfos.ClearVideoKeyframes(txCtx, aggregate.Info.ID); err != nil {
				return err
			}
			if err := s.mediaInfos.ClearAudioKeyframes(txCtx, aggregate.Info.ID); err != nil {
				return err
			}
			return s.mediaInfos.UpdateKeyframeVersion(txCtx, aggregate.Info.ID, 0)
		})
		if err != nil {
			return nil, err
		}
		for i := range aggregate.Videos {
			aggregate.Videos[i].Keyframes = nil
		}
		for i := range aggregate.Audios {
			aggregate.Audios[i].Keyframes = nil
		}
		aggregate.Info.VersionKeyframes = 0
	}

	// 3.转为dto
	result, err := mediaInfoResultFromDAO(aggregate, collection.Name)
	if err != nil {
		return nil, err
	}
	result.SourcePath = videoSource.Path

	// 4.获取外挂字幕
	externalSubtitles, err := searchExternalSubtitles(videoSource.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, apperr.ErrFileNotFound.Wrap(err)
	}
	if err != nil {
		return nil, err
	}
	for _, subtitle := range externalSubtitles {
		extension := subtitle.Extension
		link := mediaResourceLink(
			"subtitle",
			"ext-"+subtitle.Name,
			collection.Name,
			videoSource.RelativePath,
		)
		result.Subtitles = append(result.Subtitles, dto.MediaSubtitleResult{
			Title:             subtitle.Title,
			Language:          subtitle.Language,
			Codec:             subtitle.Codec,
			Extension:         &extension,
			IsDefault:         subtitle.IsDefault,
			IsForced:          subtitle.IsForced,
			IsHearingImpaired: subtitle.IsHearingImpaired,
			IsExternal:        true,
			Link:              &link,
		})
	}
	return result, nil
}

func (s *PlaybackService) GetSubtitle(ctx context.Context, params dto.GetPlaybackSubtitleParams) (*dto.OpenedPlaybackFileResult, error) {
	// 1.获取collection和videoSource
	_, videoSource, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return nil, err
	}

	// 2.如果是外挂字幕，直接读取同名路径
	if filename, ok := strings.CutPrefix(params.Name, "ext-"); ok {
		subPath := filePath.Join(filePath.Dir(videoSource.Path), filename)
		if !isSubtitleFile(subPath) {
			return nil, apperr.ErrPlaybackSubtitleUnsupported
		}
		reader, err := os.Open(subPath)
		if err != nil {
			return nil, err
		}
		return &dto.OpenedPlaybackFileResult{
			Reader: reader,
		}, nil
	}

	// 3.如果是内嵌字幕，通过videoMetadata获取
	_, err = s.videoMetadata.extractLock.WaitFor(videoSource.SHA)
	if err != nil {
		return nil, err
	}
	itemPath := fmt.Sprintf("%s/sub/%s", videoSource.SHA, params.Name)
	item, err := s.videoMetadata.metadataStore.GetItem(ctx, itemPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get subtitle with path %q: %w", itemPath, err)
	}
	return &dto.OpenedPlaybackFileResult{
		Reader: item,
	}, nil
}

func (s *PlaybackService) GetAttachment(ctx context.Context, params dto.GetPlaybackAttachmentParams) (*dto.OpenedPlaybackFileResult, error) {
	_, videoSource, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return nil, err
	}

	_, err = s.videoMetadata.extractLock.WaitFor(videoSource.SHA)
	if err != nil {
		return nil, err
	}
	itemPath := fmt.Sprintf("%s/att/%s", videoSource.SHA, params.Name)
	item, err := s.videoMetadata.metadataStore.GetItem(ctx, itemPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get attachment with path %q: %w", itemPath, err)
	}
	return &dto.OpenedPlaybackFileResult{Reader: item}, nil
}

func (s *PlaybackService) getCollectionAndVideoSource(ctx context.Context, collectionName, relPath string) (*dao.VideoCollection, *videoSource, error) {
	collection, err := s.videoCollections.GetByName(ctx, collectionName)
	if dao.IsNotFound(err) {
		return nil, nil, apperr.ErrVideoCollectionNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	videoSource, err := resolveVideoSource(collection.Path, relPath)
	if err != nil {
		return nil, nil, err
	}
	return collection, videoSource, nil
}

func (s *PlaybackService) getMediaInfo(ctx context.Context, collection *dao.VideoCollection, videoSource *videoSource) (*dao.MediaInfoAggregate, error) {
	// 1.check db是否存在collection id + path + sha值的数据，存在则组装起来
	result, err := s.tryGetMediaInfoFromDB(ctx, collection, videoSource)
	if err != nil {
		return nil, err
	}
	if result != nil {
		return result, nil
	}

	// 2.不存在，就通过ProbeURL先解析出MediaInfoResult，再回写db
	result, err = s.tryProbeMediaInfo(ctx, collection, videoSource)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PlaybackService) tryProbeMediaInfo(
	ctx context.Context,
	collection *dao.VideoCollection,
	videoSource *videoSource,
) (*dao.MediaInfoAggregate, error) {
	// 1.先调用videoMetadata的ProbeMediaInfo方法，获取dao.MediaInfoAggregate
	aggregate, err := s.videoMetadata.probeMediaInfoAggregate(ctx, videoSource.Path, videoSource.SHA)
	if err != nil {
		return nil, apperr.ErrPlaybackProbeFailed.Wrap(err)
	}
	aggregate.Info.VideoCollectionID = collection.ID
	aggregate.Info.Path = videoSource.RelativePath
	aggregate.Info.SHA = videoSource.SHA

	// 2.回写db更新media_info表和子表
	err = dao.Transaction(ctx, func(txCtx context.Context) error {
		if err := s.mediaInfos.UpsertInfo(txCtx, &aggregate.Info); err != nil {
			return err
		}
		if err := s.mediaInfos.DeleteChildren(txCtx, aggregate.Info.ID); err != nil {
			return err
		}
		for i := range aggregate.Videos {
			aggregate.Videos[i].MediaInfoID = aggregate.Info.ID
		}
		for i := range aggregate.Audios {
			aggregate.Audios[i].MediaInfoID = aggregate.Info.ID
		}
		for i := range aggregate.Subtitles {
			aggregate.Subtitles[i].MediaInfoID = aggregate.Info.ID
		}
		for i := range aggregate.Chapters {
			aggregate.Chapters[i].MediaInfoID = aggregate.Info.ID
		}
		if err := s.mediaInfos.CreateVideos(txCtx, aggregate.Videos); err != nil {
			return err
		}
		if err := s.mediaInfos.CreateAudios(txCtx, aggregate.Audios); err != nil {
			return err
		}
		if err := s.mediaInfos.CreateSubtitles(txCtx, aggregate.Subtitles); err != nil {
			return err
		}
		return s.mediaInfos.CreateChapters(txCtx, aggregate.Chapters)
	})
	if err != nil {
		return nil, fmt.Errorf("store probed media info: %w", err)
	}
	return aggregate, nil
}

func (s *PlaybackService) tryGetMediaInfoFromDB(
	ctx context.Context,
	collection *dao.VideoCollection,
	videoSource *videoSource,
) (*dao.MediaInfoAggregate, error) {
	// 带sha值查询media_info表，如果存在则查询出来
	aggregate, err := s.mediaInfos.GetByCollectionPathSHA(
		ctx,
		collection.ID,
		videoSource.RelativePath,
		videoSource.SHA,
	)
	if dao.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if aggregate.Info.VersionInfo < infoVersion {
		return nil, nil
	}

	return aggregate, nil
}

func (s *PlaybackService) extractSubs(ctx context.Context, collectionPath string, videoSource *videoSource, aggregate *dao.MediaInfoAggregate) error {
	if videoSource.SHA != aggregate.Info.SHA {
		return fmt.Errorf("video source changed before subtitle extraction")
	}
	if _, err := s.videoMetadata.extractSubs(ctx, videoSource.Path, aggregate); err != nil {
		return err
	}
	return s.mediaInfos.UpdateExtractVersionBySHA(ctx, aggregate.Info.SHA, extractVersion)
}

func mediaInfoResultFromDAO(
	aggregate *dao.MediaInfoAggregate,
	collection string,
) (*dto.MediaInfoResult, error) {
	extension := ""
	if aggregate.Info.Extension != nil {
		extension = *aggregate.Info.Extension
	}
	result := &dto.MediaInfoResult{
		Collection: collection,
		Path:       aggregate.Info.Path,
		SHA:        aggregate.Info.SHA,
		Extension:  extension,
		MIMECodec:  aggregate.Info.MIMECodec,
		Size:       aggregate.Info.Size,
		Duration:   aggregate.Info.Duration,
		Container:  aggregate.Info.Container,
		Versions: dto.MediaVersionsResult{
			Info:      int32(aggregate.Info.VersionInfo),
			Extract:   int32(aggregate.Info.VersionExtract),
			Keyframes: int32(aggregate.Info.VersionKeyframes),
		},
		Videos:    make([]dto.MediaVideoResult, 0, len(aggregate.Videos)),
		Audios:    make([]dto.MediaAudioResult, 0, len(aggregate.Audios)),
		Subtitles: make([]dto.MediaSubtitleResult, 0, len(aggregate.Subtitles)),
		Fonts:     make([]string, 0, len(aggregate.Info.Fonts)),
		Chapters:  make([]dto.MediaChapterResult, 0, len(aggregate.Chapters)),
	}

	for _, item := range aggregate.Videos {
		result.Videos = append(result.Videos, dto.MediaVideoResult{
			Index:     uint32(item.Index),
			Title:     item.Title,
			Language:  item.Language,
			Codec:     item.Codec,
			MIMECodec: item.MIMECodec,
			Width:     uint32(item.Width),
			Height:    uint32(item.Height),
			Bitrate:   uint32(item.Bitrate),
			IsDefault: item.IsDefault,
			Keyframes: storedKeyframe(item.Keyframes, item.Index),
		})
	}
	for _, item := range aggregate.Audios {
		result.Audios = append(result.Audios, dto.MediaAudioResult{
			Index:     uint32(item.Index),
			Title:     item.Title,
			Language:  item.Language,
			Codec:     item.Codec,
			MIMECodec: item.MIMECodec,
			Channels:  item.Channels,
			Bitrate:   uint32(item.Bitrate),
			IsDefault: item.IsDefault,
			Keyframes: storedKeyframe(item.Keyframes, item.Index),
		})
	}
	for _, item := range aggregate.Subtitles {
		index := uint32(item.Index)
		subtitle := dto.MediaSubtitleResult{
			Index:             &index,
			Title:             item.Title,
			Language:          item.Language,
			Codec:             item.Codec,
			Extension:         item.Extension,
			IsDefault:         item.IsDefault,
			IsForced:          item.IsForced,
			IsHearingImpaired: item.IsHearingImpaired,
		}
		if item.Extension != nil {
			name := fmt.Sprintf("%d.%s", item.Index, *item.Extension)
			link := mediaResourceLink(
				"subtitle",
				name,
				collection,
				aggregate.Info.Path,
			)
			subtitle.Link = &link
		}
		result.Subtitles = append(result.Subtitles, subtitle)
	}
	for _, name := range aggregate.Info.Fonts {
		result.Fonts = append(result.Fonts, mediaResourceLink(
			"attachment",
			name,
			collection,
			aggregate.Info.Path,
		))
	}
	for _, item := range aggregate.Chapters {
		chapterType, err := mediaChapterTypeResult(item.Type)
		if err != nil {
			return nil, err
		}
		result.Chapters = append(result.Chapters, dto.MediaChapterResult{
			StartTime: float32(item.StartMS) / 1000,
			EndTime:   float32(item.EndMS) / 1000,
			Name:      item.Name,
			Type:      chapterType,
		})
	}
	return result, nil
}

func mediaChapterTypeResult(value string) (dto.MediaChapterTypeResult, error) {
	chapterType := dto.MediaChapterTypeResult(value)
	switch chapterType {
	case dto.MediaChapterContent,
		dto.MediaChapterRecap,
		dto.MediaChapterIntro,
		dto.MediaChapterCredits,
		dto.MediaChapterPreview:
		return chapterType, nil
	default:
		return "", fmt.Errorf("invalid media chapter type %q", value)
	}
}

func mediaResourceLink(resource, name, collection, relativePath string) string {
	query := url.Values{
		"collection": {collection},
		"path":       {relativePath},
	}
	return path.Join("/api/videos/playback", resource, url.PathEscape(name)) + "?" + query.Encode()
}

func (s *PlaybackService) ListRunningStreams() []dto.PlaybackStreamStatusResult {
	bySHA := make(map[string][]ClientInfo)
	for _, info := range s.tracker.SnapshotClients() {
		bySHA[info.sha] = append(bySHA[info.sha], info)
	}

	streams := s.streams.Values()
	ret := make([]dto.PlaybackStreamStatusResult, 0, len(streams))
	for _, stream := range streams {
		if stream == nil || stream.Info == nil {
			continue
		}
		status := dto.PlaybackStreamStatusResult{
			Name:       path.Base(stream.Info.Path),
			Collection: stream.Info.Collection,
			Path:       stream.Info.Path,
			Duration:   stream.Info.Duration,
			Videos:     listVideoStatuses(stream),
			Audios:     listAudioStatuses(stream),
			Viewers:    listViewerStatuses(stream, bySHA[stream.Info.SHA]),
		}
		if len(status.Videos) == 0 && len(status.Audios) == 0 && len(status.Viewers) == 0 {
			continue
		}
		ret = append(ret, status)
	}
	sort.Slice(ret, func(i, j int) bool {
		if ret[i].Collection == ret[j].Collection {
			return ret[i].Path < ret[j].Path
		}
		return ret[i].Collection < ret[j].Collection
	})
	return ret
}

func listVideoStatuses(file *FileStream) []dto.PlaybackTranscodeStatusResult {
	videos := file.videos.Values()
	ret := make([]dto.PlaybackTranscodeStatusResult, 0, len(videos))
	for _, video := range videos {
		if video == nil || video.video == nil {
			continue
		}
		ret = append(ret, dto.PlaybackTranscodeStatusResult{
			Index:   video.video.Index,
			Quality: string(video.quality),
			Heads:   listHeadRanges(&video.Stream),
		})
	}
	sortTranscodeStatuses(ret)
	return ret
}

func listAudioStatuses(file *FileStream) []dto.PlaybackTranscodeStatusResult {
	audios := file.audios.Values()
	ret := make([]dto.PlaybackTranscodeStatusResult, 0, len(audios))
	for _, audio := range audios {
		if audio == nil || audio.audio == nil {
			continue
		}
		ret = append(ret, dto.PlaybackTranscodeStatusResult{
			Index:   audio.audio.Index,
			Quality: string(audio.quality),
			Heads:   listHeadRanges(&audio.Stream),
		})
	}
	sortTranscodeStatuses(ret)
	return ret
}

func sortTranscodeStatuses(items []dto.PlaybackTranscodeStatusResult) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Index == items[j].Index {
			return items[i].Quality < items[j].Quality
		}
		return items[i].Index < items[j].Index
	})
}

func listViewerStatuses(file *FileStream, clients []ClientInfo) []dto.PlaybackViewerStatusResult {
	ret := make([]dto.PlaybackViewerStatusResult, 0, len(clients))
	for _, info := range clients {
		var video *dto.PlaybackViewerTrackResult
		if info.video != nil {
			video = &dto.PlaybackViewerTrackResult{
				Index:   info.video.idx,
				Quality: string(info.video.quality),
				Head:    info.vhead,
			}
		}
		var audio *dto.PlaybackViewerTrackResult
		if info.audio != nil {
			audio = &dto.PlaybackViewerTrackResult{
				Index:   info.audio.idx,
				Quality: string(info.audio.quality),
				Head:    info.ahead,
			}
		}
		ret = append(ret, dto.PlaybackViewerStatusResult{
			ClientID: info.client,
			UserID:   info.userID,
			Progress: viewerProgress(file, info),
			Video:    video,
			Audio:    audio,
		})
	}
	sort.Slice(ret, func(i, j int) bool {
		if ret[i].UserID == ret[j].UserID {
			return ret[i].ClientID < ret[j].ClientID
		}
		return ret[i].UserID < ret[j].UserID
	})
	return ret
}

// 进度只看已经请求的分片，视频分片优先于音频。
func viewerProgress(file *FileStream, info ClientInfo) *float64 {
	if info.vhead >= 0 {
		seconds, ok := videoKeyframeAt(file, info.video, info.vhead)
		if !ok {
			return nil
		}
		return &seconds
	}
	if info.ahead < 0 {
		return nil
	}
	seconds, ok := audioKeyframeAt(file, info.audio, info.ahead)
	if !ok {
		return nil
	}
	return &seconds
}

func videoKeyframeAt(file *FileStream, key *VideoKey, head int32) (float64, bool) {
	if key == nil {
		return 0, false
	}
	for _, stream := range file.videos.Values() {
		if stream == nil || stream.video == nil || stream.video.Index != key.idx || stream.quality != key.quality {
			continue
		}
		return stream.keyframes.At(head)
	}
	return 0, false
}

func audioKeyframeAt(file *FileStream, key *AudioKey, head int32) (float64, bool) {
	if key == nil {
		return 0, false
	}
	for _, stream := range file.audios.Values() {
		if stream == nil || stream.audio == nil || stream.audio.Index != key.idx || stream.quality != key.quality {
			continue
		}
		return stream.keyframes.At(head)
	}
	return 0, false
}

// 读 head 和 isSegmentReady 都要持有 stream.lock。
func listHeadRanges(stream *Stream) []dto.PlaybackHeadRangeResult {
	stream.lock.RLock()
	defer stream.lock.RUnlock()

	ret := make([]dto.PlaybackHeadRangeResult, 0, len(stream.heads))
	for _, head := range stream.heads {
		if head == DeletedHead {
			continue
		}
		end := stream.file.Info.Duration

		// 防止特殊情况出现，比如head.end - 1落到了length外面，这个时候长度是比end大的
		length, _ := stream.keyframes.Length()
		if head.end-1 < length {
			end = stream.keyframes.Get(head.end - 1)
		}

		ret = append(ret, dto.PlaybackHeadRangeResult{
			Start:     stream.keyframes.Get(head.segment),
			End:       end,
			StartHead: head.segment,
			EndHead:   head.end,
			IsRunning: head.command != nil && head.command.ProcessState == nil,
		})
	}

	for i := int32(0); i < int32(len(stream.segments)); i++ {
		if !stream.isSegmentReady(i) {
			continue
		}
		start := i
		for i < int32(len(stream.segments)) && stream.isSegmentReady(i) {
			i++
		}
		end := i
		ret = append(ret, dto.PlaybackHeadRangeResult{
			Start:     stream.keyframes.Get(start),
			End:       stream.keyframes.Get(end - 1),
			StartHead: start,
			EndHead:   end,
			IsRunning: false,
		})
		i--
	}

	sort.Slice(ret, func(i, j int) bool {
		if ret[i].StartHead == ret[j].StartHead {
			return ret[i].EndHead < ret[j].EndHead
		}
		return ret[i].StartHead < ret[j].StartHead
	})
	return ret
}
