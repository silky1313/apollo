package dao

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Playback 的时间列只读，由 MySQL 默认值和 upsert 里的 CURRENT_TIMESTAMP(3) 维护。
type Playback struct {
	UserID        uint64 `gorm:"primaryKey"`
	Path          string `gorm:"primaryKey"`
	PositionSec   float64
	DurationSec   float64
	OpenCount     uint32
	FirstOpenedAt time.Time `gorm:"<-:false"`
	LastOpenedAt  time.Time `gorm:"<-:false"`
	UpdatedAt     time.Time `gorm:"<-:false"`
}

func (Playback) TableName() string { return "playback" }

type PlaybackRepository struct {
	db *gorm.DB
}

func NewPlaybackRepository(db *gorm.DB) *PlaybackRepository {
	return &PlaybackRepository{db: db}
}

var dbNow = gorm.Expr("CURRENT_TIMESTAMP(3)")

func (r *PlaybackRepository) Open(ctx context.Context, userID uint64, path string) (*Playback, error) {
	rec := Playback{UserID: userID, Path: path, OpenCount: 1}
	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"open_count":     gorm.Expr("open_count + 1"),
			"last_opened_at": dbNow,
		}),
	}).Create(&rec).Error
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, path)
}

func (r *PlaybackRepository) SaveProgress(ctx context.Context, userID uint64, path string, positionSec, durationSec float64) error {
	rec := Playback{UserID: userID, Path: path, PositionSec: positionSec, DurationSec: durationSec, OpenCount: 1}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"position_sec": positionSec,
			"duration_sec": durationSec,
			"updated_at":   dbNow,
		}),
	}).Create(&rec).Error
}

func (r *PlaybackRepository) Get(ctx context.Context, userID uint64, path string) (*Playback, error) {
	var rec Playback
	if err := r.db.WithContext(ctx).Where("user_id = ? AND path = ?", userID, path).Take(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PlaybackRepository) List(ctx context.Context, userID uint64, limit int) ([]Playback, error) {
	out := make([]Playback, 0)
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("last_opened_at DESC").Limit(limit).Find(&out).Error
	return out, err
}
