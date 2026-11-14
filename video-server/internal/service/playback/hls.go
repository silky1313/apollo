package playback

import (
	"context"
	"errors"
	"net/url"

	"github.com/silky1313/apollo/video-server/internal/dto"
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

func (s *PlaybackService) GetVideoSegment(context.Context, dto.GetVideoSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	return nil, errors.New("not implemented")
}

func (s *PlaybackService) GetAudioSegment(context.Context, dto.GetAudioSegmentParams) (*dto.OpenedPlaybackSegmentResult, error) {
	return nil, errors.New("not implemented")
}

func (s *PlaybackService) getFileStream(ctx context.Context, collectionName, relPath, sha string) (*FileStream, error) {
	ctx = context.WithoutCancel(ctx)
	stream, _ := s.streams.GetOrCreate(sha, func() *FileStream {
		return s.newFileStream(ctx, collectionName, relPath)
	})
	stream.ready.Wait()
	if stream.err != nil {
		s.streams.Remove(sha)
		return nil, stream.err
	}
	return stream, nil
}

func playbackStreamQuery(params dto.GetPlaybackBaseParams) string {
	query := url.Values{}
	query.Set("collection", params.VideoCollection)
	query.Set("path", params.Path)
	query.Set("clientId", params.ClientID)
	return query.Encode()
}
