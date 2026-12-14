package dao

import (
	"context"
	"time"

	gormclient "github.com/silky1313/apollo/video-server/internal/dao/gorm"
	"gorm.io/gorm/clause"
)

// UserMemory 的时间列只读，由 MySQL 维护。
type UserMemory struct {
	UserID    uint64 `gorm:"primaryKey"`
	Topic     string `gorm:"primaryKey"`
	Content   string
	CreatedAt time.Time `gorm:"<-:false"`
	UpdatedAt time.Time `gorm:"<-:false"`
}

func (UserMemory) TableName() string { return "user_memories" }

type UserMemoryRepository struct {
	client gormclient.Client
}

func (r *UserMemoryRepository) List(ctx context.Context, userID uint64) ([]UserMemory, error) {
	out := make([]UserMemory, 0)
	err := r.client.DB(ctx).
		Where("user_id = ?", userID).
		Order("topic ASC").
		Find(&out).Error
	return out, err
}

func (r *UserMemoryRepository) Delete(ctx context.Context, userID uint64, topic string) error {
	return r.client.DB(ctx).
		Where("user_id = ? AND topic = ?", userID, topic).
		Delete(&UserMemory{}).Error
}

func (r *UserMemoryRepository) Upsert(ctx context.Context, rec UserMemory) error {
	return r.client.DB(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"content": rec.Content,
		}),
	}).Create(&rec).Error
}
