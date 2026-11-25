package playback

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	filePath "path/filepath"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/pkg/cmap"
	"github.com/sirupsen/logrus"
)

const (
	transcodeVideoCodecPrefix = "avc1.6400"
	transcodeVideoCodec       = transcodeVideoCodecPrefix + "28"
	transcodeAudioCodec       = "mp4a.40.2"
)

// FileStream 是一个文件的播放状态，按 sha 缓存在 PlaybackService.streams 里。
// 关键帧挂在 Info 的音视频轨上，各画质共用。
type FileStream struct {
	service *PlaybackService
	ready   sync.WaitGroup
	err     error
	Info    *dto.MediaInfoResult
	// out 是这个文件的分片目录，按 sha 分在转码缓存下。
	out    string
	videos cmap.CMap[VideoKey, *VideoStream]
	audios cmap.CMap[AudioKey, *AudioStream]
}

type VideoKey struct {
	idx     uint32
	quality videoQuality
}

type AudioKey struct {
	idx     uint32
	quality audioQuality
}

func (s *PlaybackService) newFileStream(ctx context.Context, collectionName, relPath, sha string) *FileStream {
	stream := &FileStream{
		service: s,
		out:     filePath.Join(s.transcodeDir, sha),
		videos:  cmap.New[VideoKey, *VideoStream](),
		audios:  cmap.New[AudioKey, *AudioStream](),
	}
	stream.ready.Add(1)
	go func() {
		defer stream.ready.Done()
		ctx = context.WithoutCancel(ctx)
		defer func() {
			if recovered := recover(); recovered != nil {
				logrus.WithContext(ctx).WithField("path", relPath).
					Errorf("recovered from panic while retrieving metadata: %v", recovered)
				if stream.err == nil {
					stream.err = fmt.Errorf("panic while retrieving metadata: %v", recovered)
				}
			}
		}()
		info, err := s.GetMediaInfo(ctx, dto.GetMediaInfoParams{
			VideoCollection: collectionName,
			Path:            relPath,
		})
		stream.Info = info
		if err != nil {
			stream.err = err
			return
		}
	}()
	return stream
}

func (fs *FileStream) getVideoStream(ctx context.Context, idx uint32, quality videoQuality) (*VideoStream, error) {
	ctx = context.WithoutCancel(ctx)
	var createErr error
	key := VideoKey{idx: idx, quality: quality}
	stream, _ := fs.videos.GetOrCreate(key, func() *VideoStream {
		ret, err := fs.service.NewVideoStream(ctx, fs, idx, quality)
		if err != nil {
			createErr = err
			return nil
		}
		return ret
	})
	if stream == nil {
		fs.videos.Remove(key)
		if createErr == nil {
			createErr = fmt.Errorf("could not create video stream %d/%s", idx, quality)
		}
		return nil, createErr
	}
	stream.ready.Wait()
	return stream, nil
}

func (fs *FileStream) GetVideoIndex(ctx context.Context, idx uint32, quality videoQuality, query string) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getVideoStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetIndex(ctx, query)
}

func (fs *FileStream) GetVideoSegment(ctx context.Context, idx uint32, quality videoQuality, segment int32) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getVideoStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetSegment(ctx, segment)
}

func (fs *FileStream) GetVideoInit(ctx context.Context, idx uint32, quality videoQuality) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getVideoStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetInit(ctx)
}

func (fs *FileStream) getAudioStream(ctx context.Context, idx uint32, quality audioQuality) (*AudioStream, error) {
	ctx = context.WithoutCancel(ctx)
	var createErr error
	key := AudioKey{idx: idx, quality: quality}
	stream, _ := fs.audios.GetOrCreate(key, func() *AudioStream {
		ret, err := fs.service.NewAudioStream(ctx, fs, idx, quality)
		if err != nil {
			createErr = err
			return nil
		}
		return ret
	})
	if stream == nil {
		fs.audios.Remove(key)
		if createErr == nil {
			createErr = fmt.Errorf("could not create audio stream %d/%s", idx, quality)
		}
		return nil, createErr
	}
	stream.ready.Wait()
	return stream, nil
}

func (fs *FileStream) GetAudioIndex(ctx context.Context, idx uint32, quality audioQuality, query string) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getAudioStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetIndex(ctx, query)
}

func (fs *FileStream) GetAudioSegment(ctx context.Context, idx uint32, quality audioQuality, segment int32) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getAudioStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetSegment(ctx, segment)
}

func (fs *FileStream) GetAudioInit(ctx context.Context, idx uint32, quality audioQuality) (string, error) {
	ctx = context.WithoutCancel(ctx)
	stream, err := fs.getAudioStream(ctx, idx, quality)
	if err != nil {
		return "", err
	}
	return stream.GetInit(ctx)
}

func (fs *FileStream) GetMaster(query string) string {
	var master strings.Builder
	master.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n")

	if fs.Info == nil {
		return master.String()
	}
	defVideo := defaultVideo(fs.Info.Videos)
	defAudio := defaultAudio(fs.Info.Audios)

	if defAudio != nil {
		fs.writeAudioMedia(&master, defVideo, defAudio, query)
	}
	if defVideo != nil {
		fs.writeVideoVariants(&master, defVideo, defAudio, query)
	}
	return master.String()
}

func (fs *FileStream) writeAudioMedia(master *strings.Builder, defVideo *dto.MediaVideoResult, defAudio *dto.MediaAudioResult, query string) {
	var qualities []audioQuality
	for _, quality := range audioQualities {
		if quality.bitrate() <= sourceAudioQuality(*defAudio).bitrate() &&
			(defVideo == nil || quality.bitrate() <= matchAudioQuality(sourceVideoQuality(*defVideo), sourceAudioQuality(*defAudio)).bitrate()) {
			qualities = append(qualities, quality)
		}
	}
	qualities = append(qualities, audioOriginal)

	for _, audio := range fs.Info.Audios {
		for _, quality := range slices.Backward(qualities) {
			// FIXME：PCM 这类没有 MIME codec。直出 fMP4 浏览器建不出 SourceBuffer，只留 AAC 档
			// 先暂时这么处理，因为后续实际可能还有更多不能支持的音频
			if quality == audioOriginal && audio.MIMECodec == nil {
				continue
			}
			master.WriteString("#EXT-X-MEDIA:TYPE=AUDIO,")
			fmt.Fprintf(master, "GROUP-ID=\"a-%s\",", quality)
			if audio.Language != nil {
				fmt.Fprintf(master, "LANGUAGE=\"%s\",", *audio.Language)
			}
			fmt.Fprintf(master, "NAME=\"%s\",", mediaName(audio.Title, audio.Language, "Audio", audio.Index))
			if audio == *defAudio {
				master.WriteString("DEFAULT=YES,")
			}
			if quality == audioOriginal {
				fmt.Fprintf(master, "CHANNELS=\"%d\",", audio.Channels)
			} else {
				master.WriteString("CHANNELS=\"2\",")
			}
			fmt.Fprintf(master, "URI=\"audio/%d/%s/index.m3u8?%s\"\n", audio.Index, quality, query)
		}
		master.WriteByte('\n')
	}
	master.WriteByte('\n')
}

// defvideo为1920 * 1080 MIMECodec为av01.0.08M.08
// 首先先放入所有height低于1080的，也就是260，360，480，720
// 因为不是avc1.640028，所以固定加入transcode
// 再加入origin
func (fs *FileStream) writeVideoVariants(master *strings.Builder, defVideo *dto.MediaVideoResult, defAudio *dto.MediaAudioResult, query string) {
	var qualities []videoQuality
	for _, quality := range videoQualities {
		if quality.height() < defVideo.Height {
			qualities = append(qualities, quality)
		}
	}
	// transcode 是同分辨率重编码。转码器固定输出 H.264 High（avc1.640028），
	// avc1.6400 是 High profile，末两位是 level。源片已经是这个 profile 时不再加这档；
	// 源片是其它编码或没有 mimeCodec 时才加。更低分辨率的档位总会转码，original 始终保留。
	if defVideo.MIMECodec == nil || !strings.HasPrefix(*defVideo.MIMECodec, transcodeVideoCodecPrefix) {
		qualities = append(qualities, videoTranscode)
	}
	qualities = append(qualities, videoOriginal)

	if len(fs.Info.Videos) > 1 {
		for _, video := range fs.Info.Videos {
			for _, quality := range slices.Backward(qualities) {
				master.WriteString("#EXT-X-MEDIA:TYPE=VIDEO,")
				fmt.Fprintf(master, "GROUP-ID=\"%s\",", quality)
				if video.Language != nil {
					fmt.Fprintf(master, "LANGUAGE=\"%s\",", *video.Language)
				}
				fmt.Fprintf(master, "NAME=\"%s\",", mediaName(video.Title, video.Language, "Video", video.Index))
				if video.Index == defVideo.Index {
					master.WriteString("DEFAULT=YES\n")
				} else {
					fmt.Fprintf(master, "URI=\"%d/%s/index.m3u8?%s\"\n", video.Index, quality, query)
				}
			}
			master.WriteByte('\n')
		}
		master.WriteByte('\n')
	}

	aspectRatio := float32(defVideo.Width) / float32(defVideo.Height)
	mapped := sourceVideoQuality(*defVideo)
	for _, quality := range slices.Backward(qualities) {
		if quality == videoOriginal || quality == videoTranscode {
			// FIXME：PCM 这类没有 MIME codec。直出 fMP4 浏览器建不出 SourceBuffer，只留 AAC 档
			// 先暂时这么处理，因为后续实际可能还有更多不能支持的音频
			var audioGroups []audioQuality
			if defAudio == nil || defAudio.MIMECodec != nil {
				audioGroups = append(audioGroups, audioOriginal)
			}
			if defAudio != nil && (defAudio.MIMECodec == nil || *defAudio.MIMECodec != transcodeAudioCodec) {
				audioGroups = append(audioGroups, matchAudioQuality(mapped, sourceAudioQuality(*defAudio)))
			}
			for _, audioGroup := range audioGroups {
				writeStreamInf(master, streamVariant{
					averageBandwidth: uint32(math.Min(float64(defVideo.Bitrate)*0.8, float64(mapped.averageBitrate()))),
					bandwidth:        uint32(math.Min(float64(defVideo.Bitrate), float64(mapped.maxBitrate()))),
					width:            defVideo.Width,
					height:           defVideo.Height,
					codecs:           sourceVariantCodecs(quality, defVideo, defAudio, audioGroup),
					audioGroup:       audioGroup,
					hasAudio:         defAudio != nil,
					videoIndex:       defVideo.Index,
					quality:          quality,
					query:            query,
				})
			}
			continue
		}
		variant := streamVariant{
			averageBandwidth: quality.averageBitrate(),
			bandwidth:        quality.maxBitrate(),
			width:            uint32(aspectRatio*float32(quality.height()) + 0.5),
			height:           quality.height(),
			codecs:           []string{transcodeVideoCodec, transcodeAudioCodec},
			videoIndex:       defVideo.Index,
			quality:          quality,
			query:            query,
		}
		if defAudio != nil {
			variant.hasAudio = true
			variant.audioGroup = matchAudioQuality(quality, sourceAudioQuality(*defAudio))
		}
		writeStreamInf(master, variant)
	}
}

type streamVariant struct {
	averageBandwidth uint32
	bandwidth        uint32
	width            uint32
	height           uint32
	codecs           []string
	audioGroup       audioQuality
	hasAudio         bool
	videoIndex       uint32
	quality          videoQuality
	query            string
}

func writeStreamInf(master *strings.Builder, variant streamVariant) {
	master.WriteString("#EXT-X-STREAM-INF:")
	fmt.Fprintf(master, "AVERAGE-BANDWIDTH=%d,", variant.averageBandwidth)
	fmt.Fprintf(master, "BANDWIDTH=%d,", variant.bandwidth)
	fmt.Fprintf(master, "RESOLUTION=%dx%d,", variant.width, variant.height)
	if len(variant.codecs) > 0 {
		fmt.Fprintf(master, "CODECS=\"%s\",", strings.Join(variant.codecs, ","))
	}
	if variant.hasAudio {
		fmt.Fprintf(master, "AUDIO=\"a-%s\",", variant.audioGroup)
	}
	master.WriteString("CLOSED-CAPTIONS=NONE\n")
	fmt.Fprintf(master, "%d/%s/index.m3u8?%s\n", variant.videoIndex, variant.quality, variant.query)
}

func sourceVariantCodecs(quality videoQuality, video *dto.MediaVideoResult, audio *dto.MediaAudioResult, audioGroup audioQuality) []string {
	var codecs []string
	if quality == videoOriginal {
		if video.MIMECodec != nil {
			codecs = append(codecs, *video.MIMECodec)
		}
	} else {
		codecs = append(codecs, transcodeVideoCodec)
	}
	if audioGroup == audioOriginal {
		if audio != nil && audio.MIMECodec != nil {
			codecs = append(codecs, *audio.MIMECodec)
		}
	} else {
		codecs = append(codecs, transcodeAudioCodec)
	}
	return codecs
}

func defaultVideo(videos []dto.MediaVideoResult) *dto.MediaVideoResult {
	for i := range videos {
		if videos[i].IsDefault {
			return &videos[i]
		}
	}
	if len(videos) == 0 {
		return nil
	}
	return &videos[0]
}

func defaultAudio(audios []dto.MediaAudioResult) *dto.MediaAudioResult {
	for i := range audios {
		if audios[i].IsDefault {
			return &audios[i]
		}
	}
	if len(audios) == 0 {
		return nil
	}
	return &audios[0]
}

func mediaName(title, language *string, kind string, index uint32) string {
	if title != nil {
		return *title
	}
	if language != nil {
		return *language
	}
	return fmt.Sprintf("%s %d", kind, index)
}
