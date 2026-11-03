package service

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/silky1313/apollo/server/internal/dao"
	"github.com/silky1313/apollo/server/internal/dto"
	"gorm.io/gorm"
)

type memoryVideoCollectionRepository struct {
	mu     sync.Mutex
	nextID uint64
	items  map[uint64]dao.VideoCollection
}

func newMemoryVideoCollectionRepository() *memoryVideoCollectionRepository {
	return &memoryVideoCollectionRepository{
		nextID: 1,
		items:  make(map[uint64]dao.VideoCollection),
	}
}

type memoryVideoViewHistoryRepository struct {
	histories map[uint64]int
}

func (r *memoryVideoViewHistoryRepository) DeleteByVideoCollection(_ context.Context, id uint64) error {
	delete(r.histories, id)
	return nil
}

type directTransactor struct{}

func (directTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *memoryVideoCollectionRepository) List(context.Context) ([]dao.VideoCollection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]dao.VideoCollection, 0, len(r.items))
	for id := uint64(1); id < r.nextID; id++ {
		if item, ok := r.items[id]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

func (r *memoryVideoCollectionRepository) Create(_ context.Context, name, path string) (*dao.VideoCollection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, item := range r.items {
		if item.Name == name {
			return nil, gorm.ErrDuplicatedKey
		}
	}
	item := dao.VideoCollection{ID: r.nextID, Name: name, Path: path}
	r.nextID++
	r.items[item.ID] = item
	return &item, nil
}

func (r *memoryVideoCollectionRepository) Update(_ context.Context, id uint64, name, path string) (*dao.VideoCollection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.items[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	for otherID, other := range r.items {
		if otherID != id && other.Name == name {
			return nil, gorm.ErrDuplicatedKey
		}
	}
	item.Name, item.Path = name, path
	r.items[id] = item
	return &item, nil
}

func (r *memoryVideoCollectionRepository) Delete(_ context.Context, id uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[id]; !ok {
		return gorm.ErrRecordNotFound
	}
	delete(r.items, id)
	return nil
}

func TestVideoCollectionServiceLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryVideoCollectionRepository()
	history := &memoryVideoViewHistoryRepository{histories: make(map[uint64]int)}
	svc := NewVideoCollectionService(repo, history, directTransactor{})
	dir := t.TempDir()

	created, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: " 电影 ", Path: filepath.Join(dir, ".")})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Name != "电影" || created.Path != dir {
		t.Fatalf("created = %+v", created)
	}
	history.histories[created.ID] = 2

	renamed, err := svc.Update(ctx, created.ID, dto.UpdateVideoCollectionParams{Name: "经典电影", Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "经典电影" || history.histories[created.ID] != 2 {
		t.Fatalf("renamed = %+v histories = %v", renamed, history.histories)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := history.histories[created.ID]; ok {
		t.Fatalf("history for deleted video collection %d remains", created.ID)
	}

	recreated, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: "经典电影", Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if recreated.ID == created.ID {
		t.Fatalf("recreated id = %d", recreated.ID)
	}
}

func TestVideoCollectionServiceErrors(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryVideoCollectionRepository()
	history := &memoryVideoViewHistoryRepository{histories: make(map[uint64]int)}
	svc := NewVideoCollectionService(repo, history, directTransactor{})
	dir := t.TempDir()

	if _, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: "电影", Path: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: "电影", Path: dir}); !errors.Is(err, ErrVideoCollectionNameTaken) {
		t.Fatalf("duplicate error = %v", err)
	}
	if _, err := svc.Update(ctx, 999, dto.UpdateVideoCollectionParams{Name: "缺失", Path: dir}); !errors.Is(err, ErrVideoCollectionNotFound) {
		t.Fatalf("update error = %v", err)
	}
	if err := svc.Delete(ctx, 999); !errors.Is(err, ErrVideoCollectionNotFound) {
		t.Fatalf("delete error = %v", err)
	}
	if _, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: " ", Path: dir}); !errors.Is(err, ErrVideoCollectionInvalidName) {
		t.Fatalf("name error = %v", err)
	}
	if _, err := svc.Create(ctx, dto.CreateVideoCollectionParams{Name: "无效路径", Path: filepath.Join(dir, "missing")}); !errors.Is(err, ErrVideoCollectionInvalidPath) {
		t.Fatalf("path error = %v", err)
	}
}
