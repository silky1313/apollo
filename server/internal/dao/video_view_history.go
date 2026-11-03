package dao

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VideoViewHistory 的时间列只读，由 MySQL 维护。
type VideoViewHistory struct {
	UserID            uint64 `gorm:"primaryKey"`
	VideoCollectionID uint64 `gorm:"primaryKey"`
	Path              string `gorm:"primaryKey"`
	PositionSec       float64
	DurationSec       float64
	CreatedAt         time.Time `gorm:"<-:false"`
	UpdatedAt         time.Time `gorm:"<-:false"`
}

func (VideoViewHistory) TableName() string { return "video_view_history" }

type videoViewHistoryRepository struct {
	db *gorm.DB
}

func (r *videoViewHistoryRepository) UpdateHistory(ctx context.Context, rec VideoViewHistory) error {
	return database(ctx, r.db).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"position_sec": rec.PositionSec,
			"duration_sec": rec.DurationSec,
		}),
	}).Create(&rec).Error
}

func (r *videoViewHistoryRepository) DeleteByVideoCollection(ctx context.Context, videoCollectionID uint64) error {
	return database(ctx, r.db).
		Where("video_collection_id = ?", videoCollectionID).
		Delete(&VideoViewHistory{}).Error
}

func (r *videoViewHistoryRepository) Get(
	ctx context.Context,
	userID,
	videoCollectionID uint64,
	path string,
) (*VideoViewHistory, error) {
	var rec VideoViewHistory
	err := database(ctx, r.db).
		Where("user_id = ? AND video_collection_id = ? AND path = ?", userID, videoCollectionID, path).
		Take(&rec).Error
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *videoViewHistoryRepository) List(ctx context.Context, userID uint64, limit int) ([]VideoViewHistory, error) {
	out := make([]VideoViewHistory, 0)
	err := database(ctx, r.db).
		Where("user_id = ?", userID).
		Order("updated_at DESC").
		Limit(limit).
		Find(&out).Error
	return out, err
}
