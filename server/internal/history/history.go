package history

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/silky/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	finishedRemainSec = 30
	finishedRatio     = 0.9
	minResumeSec      = 5
	// 位置不到这个秒数视为「点开未看」。
	barelyWatchedSec = 30
)

var ErrNotFound = apperr.New(http.StatusNotFound, "history.not_found")

// Record 的时间列只读，由 MySQL 默认值和 upsert 里的 CURRENT_TIMESTAMP(3) 维护。
type Record struct {
	UserID        uint64    `gorm:"primaryKey" json:"-"`
	Path          string    `gorm:"primaryKey" json:"path"`
	PositionSec   float64   `json:"positionSec"`
	DurationSec   float64   `json:"durationSec"`
	OpenCount     uint32    `json:"openCount"`
	FirstOpenedAt time.Time `gorm:"<-:false" json:"firstOpenedAt"`
	LastOpenedAt  time.Time `gorm:"<-:false" json:"lastOpenedAt"`
	UpdatedAt     time.Time `gorm:"<-:false" json:"updatedAt"`
}

func (Record) TableName() string { return "playback" }

func (r *Record) Finished() bool {
	if r.DurationSec <= 0 {
		return false
	}
	return r.DurationSec-r.PositionSec < finishedRemainSec || r.PositionSec/r.DurationSec >= finishedRatio
}

// BarelyWatched 表示点开过但几乎没看。
func (r *Record) BarelyWatched() bool {
	return !r.Finished() && r.PositionSec < barelyWatchedSec
}

// ResumeSec 返回下次打开应跳到的位置，0 表示从片头开始。
func (r *Record) ResumeSec() float64 {
	if r.Finished() || r.PositionSec < minResumeSec {
		return 0
	}
	return r.PositionSec
}

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

var dbNow = gorm.Expr("CURRENT_TIMESTAMP(3)")

// Open 记一次点开，位置保持不变。
func (r *Repo) Open(ctx context.Context, userID uint64, path string) (*Record, error) {
	rec := Record{UserID: userID, Path: path, OpenCount: 1}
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

func (r *Repo) SaveProgress(ctx context.Context, userID uint64, path string, positionSec, durationSec float64) error {
	rec := Record{UserID: userID, Path: path, PositionSec: positionSec, DurationSec: durationSec, OpenCount: 1}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.Assignments(map[string]any{
			"position_sec": positionSec,
			"duration_sec": durationSec,
			"updated_at":   dbNow,
		}),
	}).Create(&rec).Error
}

func (r *Repo) Get(ctx context.Context, userID uint64, path string) (*Record, error) {
	var rec Record
	err := r.db.WithContext(ctx).Where("user_id = ? AND path = ?", userID, path).Take(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// List 按最近打开从新到旧返回。
func (r *Repo) List(ctx context.Context, userID uint64, limit int) ([]Record, error) {
	out := make([]Record, 0)
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("last_opened_at DESC").Limit(limit).Find(&out).Error
	return out, err
}
