package playback

import (
	"context"
	"errors"
	"net/url"
	"os"

	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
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

func playbackStreamQuery(params dto.GetPlaybackBaseParams) string {
	query := url.Values{}
	query.Set("collection", params.VideoCollection)
	query.Set("path", params.Path)
	query.Set("clientId", params.ClientID)
	return query.Encode()
}
