package dao

import (
	"context"
	"errors"
	"time"

	gormclient "github.com/silky1313/apollo/video-server/internal/dao/gorm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type MediaInfo struct {
	ID                uint64 `gorm:"primaryKey"`
	VideoCollectionID uint64
	Path              string
	SHA               string `gorm:"column:sha"`
	Extension         *string
	MIMECodec         *string `gorm:"column:mime_codec"`
	Size              int64
	Duration          float64
	Container         *string
	Fonts             []string  `gorm:"serializer:json"`
	VersionInfo       int       `gorm:"column:ver_info"`
	VersionExtract    int       `gorm:"column:ver_extract"`
	VersionKeyframes  int       `gorm:"column:ver_keyframes"`
	CreatedAt         time.Time `gorm:"<-:false"`
	UpdatedAt         time.Time `gorm:"<-:false"`
}

func (MediaInfo) TableName() string { return "media_info" }

type MediaVideo struct {
	MediaInfoID uint64 `gorm:"primaryKey"`
	Index       int    `gorm:"column:idx;primaryKey"`
	Title       *string
	Language    *string
	Codec       string
	MIMECodec   *string `gorm:"column:mime_codec"`
	Width       int
	Height      int
	Bitrate     int
	IsDefault   bool
	Keyframes   []byte
	CreatedAt   time.Time `gorm:"<-:false"`
	UpdatedAt   time.Time `gorm:"<-:false"`
}

func (MediaVideo) TableName() string { return "media_videos" }

type MediaAudio struct {
	MediaInfoID uint64 `gorm:"primaryKey"`
	Index       int    `gorm:"column:idx;primaryKey"`
	Title       *string
	Language    *string
	Codec       string
	MIMECodec   *string `gorm:"column:mime_codec"`
	Channels    int
	Bitrate     int
	IsDefault   bool
	Keyframes   []byte
	CreatedAt   time.Time `gorm:"<-:false"`
	UpdatedAt   time.Time `gorm:"<-:false"`
}

func (MediaAudio) TableName() string { return "media_audios" }

type MediaSubtitle struct {
	MediaInfoID       uint64 `gorm:"primaryKey"`
	Index             int    `gorm:"column:idx;primaryKey"`
	Title             *string
	Language          *string
	Codec             string
	Extension         *string
	IsDefault         bool
	IsForced          bool
	IsHearingImpaired bool
	CreatedAt         time.Time `gorm:"<-:false"`
	UpdatedAt         time.Time `gorm:"<-:false"`
}

func (MediaSubtitle) TableName() string { return "media_subtitles" }

type MediaChapter struct {
	MediaInfoID uint64 `gorm:"primaryKey"`
	StartMS     int    `gorm:"column:start_ms;primaryKey"`
	EndMS       int    `gorm:"column:end_ms"`
	Name        string
	Type        string
	CreatedAt   time.Time `gorm:"<-:false"`
	UpdatedAt   time.Time `gorm:"<-:false"`
}

func (MediaChapter) TableName() string { return "media_chapters" }

type MediaInfoAggregate struct {
	Info      MediaInfo
	Videos    []MediaVideo
	Audios    []MediaAudio
	Subtitles []MediaSubtitle
	Chapters  []MediaChapter
}

type MediaInfoRepository struct {
	client gormclient.Client
}

func (r *MediaInfoRepository) GetByCollectionPath(
	ctx context.Context,
	videoCollectionID uint64,
	path string,
) (*MediaInfoAggregate, error) {
	var info MediaInfo
	err := r.client.DB(ctx).
		Where("video_collection_id = ? AND path = ?", videoCollectionID, path).
		Take(&info).Error
	if err != nil {
		return nil, err
	}
	return r.loadAggregate(ctx, info)
}

func (r *MediaInfoRepository) GetByCollectionPathSHA(
	ctx context.Context,
	videoCollectionID uint64,
	path,
	sha string,
) (*MediaInfoAggregate, error) {
	var info MediaInfo
	err := r.client.DB(ctx).
		Where(
			"video_collection_id = ? AND path = ? AND sha = ?",
			videoCollectionID,
			path,
			sha,
		).
		Take(&info).Error
	if err != nil {
		return nil, err
	}
	return r.loadAggregate(ctx, info)
}

func (r *MediaInfoRepository) GetInfoByCollectionPathForUpdate(
	ctx context.Context,
	videoCollectionID uint64,
	path string,
) (*MediaInfo, error) {
	var info MediaInfo
	err := r.client.DB(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("video_collection_id = ? AND path = ?", videoCollectionID, path).
		Take(&info).Error
	if err != nil {
		return nil, err
	}
	return &info, nil
}

func (r *MediaInfoRepository) GetCurrentBySHA(
	ctx context.Context,
	sha string,
	version int,
) (*MediaInfoAggregate, error) {
	var info MediaInfo
	err := r.client.DB(ctx).
		Where("sha = ? AND ver_info = ?", sha, version).
		Order("id ASC").
		Take(&info).Error
	if err != nil {
		return nil, err
	}
	return r.loadAggregate(ctx, info)
}

func (r *MediaInfoRepository) UpsertInfo(ctx context.Context, info *MediaInfo) error {
	err := r.client.DB(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "video_collection_id"}, {Name: "path"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"sha",
			"extension",
			"mime_codec",
			"size",
			"duration",
			"container",
			"fonts",
			"ver_info",
			"ver_extract",
			"ver_keyframes",
		}),
	}).Create(info).Error
	if err != nil {
		return err
	}
	var current MediaInfo
	err = r.client.DB(ctx).
		Select("id").
		Where("video_collection_id = ? AND path = ?", info.VideoCollectionID, info.Path).
		Take(&current).Error
	if err != nil {
		return err
	}
	info.ID = current.ID
	return nil
}

func (r *MediaInfoRepository) DeleteChildren(ctx context.Context, mediaInfoID uint64) error {
	db := r.client.DB(ctx)
	for _, model := range []any{&MediaVideo{}, &MediaAudio{}, &MediaSubtitle{}, &MediaChapter{}} {
		if err := db.Where("media_info_id = ?", mediaInfoID).Delete(model).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *MediaInfoRepository) CreateVideos(ctx context.Context, items []MediaVideo) error {
	if len(items) == 0 {
		return nil
	}
	return r.client.DB(ctx).Create(&items).Error
}

func (r *MediaInfoRepository) CreateAudios(ctx context.Context, items []MediaAudio) error {
	if len(items) == 0 {
		return nil
	}
	return r.client.DB(ctx).Create(&items).Error
}

func (r *MediaInfoRepository) CreateSubtitles(ctx context.Context, items []MediaSubtitle) error {
	if len(items) == 0 {
		return nil
	}
	return r.client.DB(ctx).Create(&items).Error
}

func (r *MediaInfoRepository) CreateChapters(ctx context.Context, items []MediaChapter) error {
	if len(items) == 0 {
		return nil
	}
	return r.client.DB(ctx).Create(&items).Error
}

func (r *MediaInfoRepository) UpdateExtractVersionBySHA(
	ctx context.Context,
	sha string,
	version int,
) error {
	return r.client.DB(ctx).
		Model(&MediaInfo{}).
		Where("sha = ?", sha).
		Update("ver_extract", version).Error
}

func (r *MediaInfoRepository) ClearVideoKeyframes(ctx context.Context, mediaInfoID uint64) error {
	return r.client.DB(ctx).
		Model(&MediaVideo{}).
		Where("media_info_id = ?", mediaInfoID).
		Update("keyframes", nil).Error
}

func (r *MediaInfoRepository) ClearAudioKeyframes(ctx context.Context, mediaInfoID uint64) error {
	return r.client.DB(ctx).
		Model(&MediaAudio{}).
		Where("media_info_id = ?", mediaInfoID).
		Update("keyframes", nil).Error
}

func (r *MediaInfoRepository) UpdateKeyframeVersion(
	ctx context.Context,
	mediaInfoID uint64,
	version int,
) error {
	return r.client.DB(ctx).
		Model(&MediaInfo{}).
		Where("id = ?", mediaInfoID).
		Update("ver_keyframes", version).Error
}

func (r *MediaInfoRepository) UpdateVideoKeyframesBySHA(
	ctx context.Context,
	sha string,
	index int,
	keyframes []byte,
) error {
	return r.updateKeyframesBySHA(ctx, &MediaVideo{}, sha, index, keyframes)
}

func (r *MediaInfoRepository) UpdateAudioKeyframesBySHA(
	ctx context.Context,
	sha string,
	index int,
	keyframes []byte,
) error {
	return r.updateKeyframesBySHA(ctx, &MediaAudio{}, sha, index, keyframes)
}

func (r *MediaInfoRepository) UpdateKeyframeVersionBySHA(
	ctx context.Context,
	sha string,
	version int,
) error {
	return r.client.DB(ctx).
		Model(&MediaInfo{}).
		Where("sha = ?", sha).
		Update("ver_keyframes", version).Error
}

func (r *MediaInfoRepository) CountBySHA(ctx context.Context, sha string) (int64, error) {
	var count int64
	err := r.client.DB(ctx).Model(&MediaInfo{}).Where("sha = ?", sha).Count(&count).Error
	return count, err
}

func (r *MediaInfoRepository) ListByVideoCollection(
	ctx context.Context,
	videoCollectionID uint64,
) ([]MediaInfo, error) {
	items := make([]MediaInfo, 0)
	err := r.client.DB(ctx).
		Select("id", "sha").
		Where("video_collection_id = ?", videoCollectionID).
		Find(&items).Error
	return items, err
}

func (r *MediaInfoRepository) DeleteInfo(ctx context.Context, id uint64) error {
	return r.client.DB(ctx).Where("id = ?", id).Delete(&MediaInfo{}).Error
}

func (r *MediaInfoRepository) updateKeyframesBySHA(
	ctx context.Context,
	model any,
	sha string,
	index int,
	keyframes []byte,
) error {
	db := r.client.DB(ctx)
	mediaInfoIDs := db.Model(&MediaInfo{}).Select("id").Where("sha = ?", sha)
	return db.Model(model).
		Where("media_info_id IN (?) AND idx = ?", mediaInfoIDs, index).
		Update("keyframes", keyframes).Error
}

func (r *MediaInfoRepository) loadAggregate(
	ctx context.Context,
	info MediaInfo,
) (*MediaInfoAggregate, error) {
	db := r.client.DB(ctx)
	out := &MediaInfoAggregate{
		Info:      info,
		Videos:    make([]MediaVideo, 0),
		Audios:    make([]MediaAudio, 0),
		Subtitles: make([]MediaSubtitle, 0),
		Chapters:  make([]MediaChapter, 0),
	}
	if err := db.Where("media_info_id = ?", info.ID).Order("idx ASC").Find(&out.Videos).Error; err != nil {
		return nil, err
	}
	if err := db.Where("media_info_id = ?", info.ID).Order("idx ASC").Find(&out.Audios).Error; err != nil {
		return nil, err
	}
	if err := db.Where("media_info_id = ?", info.ID).Order("idx ASC").Find(&out.Subtitles).Error; err != nil {
		return nil, err
	}
	if err := db.Where("media_info_id = ?", info.ID).Order("start_ms ASC").Find(&out.Chapters).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func IsMediaInfoNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}
