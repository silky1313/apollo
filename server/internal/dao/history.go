package dao

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VideoViewHistory 的时间列只读，由 MySQL 默认值和进度更新里的 CURRENT_TIMESTAMP(3) 维护。
type VideoViewHistory struct {
	UserID         uint64 `gorm:"primaryKey"`
	CollectionName string `gorm:"primaryKey"`
	Path           string `gorm:"primaryKey"`
	PositionSec    float64
	DurationSec    float64
	CreatedAt      time.Time `gorm:"<-:false"`
	UpdatedAt      time.Time `gorm:"<-:false"`
}

func (VideoViewHistory) TableName() string { return "video_view_history" }

type historyRepository struct {
	db *gorm.DB
}

var dbNow = gorm.Expr("CURRENT_TIMESTAMP(3)")

func (r *historyRepository) UpdateHistory(ctx context.Context, rec VideoViewHistory) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"position_sec": rec.PositionSec,
			"duration_sec": rec.DurationSec,
			"updated_at":   dbNow,
		}),
	}).Create(&rec).Error
}

func (r *historyRepository) Get(ctx context.Context, userID uint64, collection, path string) (*VideoViewHistory, error) {
	var rec VideoViewHistory
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND collection_name = ? AND path = ?", userID, collection, path).
		Take(&rec).Error
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *historyRepository) List(ctx context.Context, userID uint64, limit int) ([]VideoViewHistory, error) {
	out := make([]VideoViewHistory, 0)
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("updated_at DESC").Limit(limit).Find(&out).Error
	return out, err
}
