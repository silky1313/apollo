package dao

import (
	"context"
	"time"

	gormclient "github.com/silky1313/apollo/video-server/internal/dao/gorm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type VideoCollection struct {
	ID        uint64 `gorm:"primaryKey"`
	Name      string
	Path      string
	CreatedAt time.Time `gorm:"<-:false"`
	UpdatedAt time.Time `gorm:"<-:false"`
}

func (VideoCollection) TableName() string { return "video_collections" }

type VideoCollectionRepository struct {
	client gormclient.Client
}

func (r *VideoCollectionRepository) List(ctx context.Context) ([]VideoCollection, error) {
	out := make([]VideoCollection, 0)
	err := r.client.DB(ctx).Order("id ASC").Find(&out).Error
	return out, err
}

func (r *VideoCollectionRepository) GetByID(ctx context.Context, id uint64) (*VideoCollection, error) {
	return r.first(ctx, "id = ?", id)
}

func (r *VideoCollectionRepository) GetByIDForUpdate(ctx context.Context, id uint64) (*VideoCollection, error) {
	return r.firstForUpdate(ctx, "id = ?", id)
}

func (r *VideoCollectionRepository) GetByName(ctx context.Context, name string) (*VideoCollection, error) {
	return r.first(ctx, "name = ?", name)
}

func (r *VideoCollectionRepository) Create(ctx context.Context, name, path string) (*VideoCollection, error) {
	item := VideoCollection{Name: name, Path: path}
	if err := r.client.DB(ctx).Create(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *VideoCollectionRepository) Update(ctx context.Context, id uint64, name, path string) (*VideoCollection, error) {
	result := r.client.DB(ctx).Model(&VideoCollection{}).Where("id = ?", id).Updates(map[string]any{
		"name": name,
		"path": path,
	})
	if result.Error != nil {
		return nil, result.Error
	}
	return r.GetByID(ctx, id)
}

func (r *VideoCollectionRepository) Delete(ctx context.Context, id uint64) error {
	result := r.client.DB(ctx).Where("id = ?", id).Delete(&VideoCollection{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *VideoCollectionRepository) first(ctx context.Context, query string, args ...any) (*VideoCollection, error) {
	var item VideoCollection
	if err := r.client.DB(ctx).Where(query, args...).Take(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *VideoCollectionRepository) firstForUpdate(ctx context.Context, query string, args ...any) (*VideoCollection, error) {
	var item VideoCollection
	if err := r.client.DB(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(query, args...).
		Take(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}
