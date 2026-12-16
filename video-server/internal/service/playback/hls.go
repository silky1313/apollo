package playback

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/sirupsen/logrus"
)

func (s *PlaybackService) GetMaster(ctx context.Context, params dto.GetMasterParams) (string, error) {
	ctx = context.WithoutCancel(ctx)
	_, source, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return "", err
	}
	stream, err := s.getFileStream(ctx, params.VideoCollection, source.RelativePath, source.SHA)
	if err != nil {
		return "", err
	}
	s.track(ClientInfo{
		client: params.ClientID,
		userID: params.UserID,
		sha:    source.SHA,
		path:   path.Join(params.VideoCollection, source.RelativePath),
		vhead:  -1,
		ahead:  -1,
	})
	return stream.GetMaster(playbackStreamQuery(params.GetPlaybackBaseParams)), nil
}

func (s *PlaybackService) GetVideoIndex(ctx context.Context, params dto.GetVideoIndexParams) (string, error) {
	ctx = context.WithoutCancel(ctx)
	_, source, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return "", err
	}
	stream, err := s.getFileStream(ctx, params.VideoCollection, source.RelativePath, source.SHA)
	if err != nil {
		return "", err
	}
	s.track(ClientInfo{
		client: params.ClientID,
		userID: params.UserID,
		sha:    source.SHA,
		path:   path.Join(params.VideoCollection, source.RelativePath),
		video:  &VideoKey{idx: params.Video, quality: videoQuality(params.Quality)},
		vhead:  -1,
		ahead:  -1,
	})
	return stream.GetVideoIndex(ctx, params.Video, videoQuality(params.Quality), playbackStreamQuery(params.GetPlaybackBaseParams))
}

func (s *PlaybackService) GetAudioIndex(ctx context.Context, params dto.GetAudioIndexParams) (string, error) {
	ctx = context.WithoutCancel(ctx)
	_, source, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return "", err
	}
	stream, err := s.getFileStream(ctx, params.VideoCollection, source.RelativePath, source.SHA)
	if err != nil {
		return "", err
	}
	s.track(ClientInfo{
		client: params.ClientID,
		userID: params.UserID,
		sha:    source.SHA,
		path:   path.Join(params.VideoCollection, source.RelativePath),
		audio:  &AudioKey{idx: params.Audio, quality: audioQuality(params.Quality)},
		vhead:  -1,
		ahead:  -1,
	})
	return stream.GetAudioIndex(ctx, params.Audio, audioQuality(params.Quality), playbackStreamQuery(params.GetPlaybackBaseParams))
}

func (s *PlaybackService) GetVideoSegment(ctx context.Context, params dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	ctx = context.WithoutCancel(ctx)
	_, source, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return nil, err
	}
	stream, err := s.getFileStream(ctx, params.VideoCollection, source.RelativePath, source.SHA)
	if err != nil {
		return nil, err
	}
	var segmentPath string
	if params.Init {
		segmentPath, err = stream.GetVideoInit(ctx, params.Video, videoQuality(params.Quality))
	} else {
		s.track(ClientInfo{
			client: params.ClientID,
			userID: params.UserID,
			sha:    source.SHA,
			path:   path.Join(params.VideoCollection, source.RelativePath),
			video:  &VideoKey{idx: params.Video, quality: videoQuality(params.Quality)},
			vhead:  params.Segment,
			ahead:  -1,
		})
		segmentPath, err = stream.GetVideoSegment(ctx, params.Video, videoQuality(params.Quality), params.Segment)
	}
	if err != nil {
		return nil, segmentRequestError(err)
	}
	return openPlaybackSegment(segmentPath)
}

func (s *PlaybackService) GetAudioSegment(ctx context.Context, params dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	ctx = context.WithoutCancel(ctx)
	_, source, err := s.getCollectionAndVideoSource(ctx, params.VideoCollection, params.Path)
	if err != nil {
		return nil, err
	}
	stream, err := s.getFileStream(ctx, params.VideoCollection, source.RelativePath, source.SHA)
	if err != nil {
		return nil, err
	}
	var segmentPath string
	if params.Init {
		segmentPath, err = stream.GetAudioInit(ctx, params.Audio, audioQuality(params.Quality))
	} else {
		s.track(ClientInfo{
			client: params.ClientID,
			userID: params.UserID,
			sha:    source.SHA,
			path:   path.Join(params.VideoCollection, source.RelativePath),
			audio:  &AudioKey{idx: params.Audio, quality: audioQuality(params.Quality)},
			vhead:  -1,
			ahead:  params.Segment,
		})
		segmentPath, err = stream.GetAudioSegment(ctx, params.Audio, audioQuality(params.Quality), params.Segment)
	}
	if err != nil {
		return nil, segmentRequestError(err)
	}
	return openPlaybackSegment(segmentPath)
}

func (s *PlaybackService) getFileStream(ctx context.Context, collectionName, relPath, sha string) (*FileStream, error) {
	ctx = context.WithoutCancel(ctx)
	stream, _ := s.streams.GetOrCreate(sha, func() *FileStream {
		return s.newFileStream(ctx, collectionName, relPath, sha)
	})
	stream.ready.Wait()
	if stream.err != nil {
		s.streams.Remove(sha)
		return nil, stream.err
	}
	return stream, nil
}

func segmentRequestError(err error) error {
	switch {
	case errors.Is(err, ErrSegmentOutOfRange):
		return apperr.ErrPlaybackSegmentNotFound
	case errors.Is(err, errSegmentTimeout):
		return apperr.ErrTimeout.Wrap(err)
	default:
		return err
	}
}

func openPlaybackSegment(path string) (*dto.OpenedPlaybackSegmentResult, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return &dto.OpenedPlaybackSegmentResult{Reader: file, Info: info}, nil
}

// track 非阻塞上报观众位置。channel 满了就丢弃，下一次请求会再报。
func (s *PlaybackService) track(info ClientInfo) {
	select {
	case s.clientChan <- info:
	default:
		logrus.WithFields(logrus.Fields{
			"client": info.client,
			"sha":    info.sha,
		}).Warn("client tracking channel full, dropping update")
	}
}

// userID 留在观众状态里，m3u8 query 不带它。
func playbackStreamQuery(params dto.GetPlaybackBaseParams) string {
	query := url.Values{}
	query.Set("collection", params.VideoCollection)
	query.Set("path", params.Path)
	query.Set("clientId", params.ClientID)
	return query.Encode()
}
