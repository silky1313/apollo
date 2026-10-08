package history

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	finishedRemainSec = 30
	finishedRatio     = 0.9
	minResumeSec      = 5
	// 位置不到这个秒数视为「点开未看」。
	barelyWatchedSec = 30
)

var ErrNotFound = errors.New("playback not found")

type Record struct {
	Path          string    `json:"path"`
	PositionSec   float64   `json:"positionSec"`
	DurationSec   float64   `json:"durationSec"`
	OpenCount     uint32    `json:"openCount"`
	FirstOpenedAt time.Time `json:"firstOpenedAt"`
	LastOpenedAt  time.Time `json:"lastOpenedAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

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
	db *sql.DB
}

func NewRepo(db *sql.DB) *Repo {
	return &Repo{db: db}
}

const columns = `path, position_sec, duration_sec, open_count, first_opened_at, last_opened_at, updated_at`

// Open 记一次点开，位置保持不变。
func (r *Repo) Open(ctx context.Context, userID uint64, path string) (*Record, error) {
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx, `
INSERT INTO playback (user_id, path, position_sec, duration_sec, open_count, first_opened_at, last_opened_at, updated_at)
VALUES (?, ?, 0, 0, 1, ?, ?, ?) AS new
ON DUPLICATE KEY UPDATE
  open_count = playback.open_count + 1,
  last_opened_at = new.last_opened_at`,
		userID, path, now, now, now)
	if err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, path)
}

func (r *Repo) SaveProgress(ctx context.Context, userID uint64, path string, positionSec, durationSec float64) error {
	now := time.Now().UTC()
	_, err := r.db.ExecContext(ctx, `
INSERT INTO playback (user_id, path, position_sec, duration_sec, open_count, first_opened_at, last_opened_at, updated_at)
VALUES (?, ?, ?, ?, 1, ?, ?, ?) AS new
ON DUPLICATE KEY UPDATE
  position_sec = new.position_sec,
  duration_sec = new.duration_sec,
  updated_at = new.updated_at`,
		userID, path, positionSec, durationSec, now, now, now)
	return err
}

func (r *Repo) Get(ctx context.Context, userID uint64, path string) (*Record, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+columns+` FROM playback WHERE user_id = ? AND path = ?`, userID, path)
	rec, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return rec, err
}

// List 按最近打开从新到旧返回。
func (r *Repo) List(ctx context.Context, userID uint64, limit int) ([]Record, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+columns+` FROM playback WHERE user_id = ? ORDER BY last_opened_at DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Record, 0)
	for rows.Next() {
		rec, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rec)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scan(s rowScanner) (*Record, error) {
	var rec Record
	if err := s.Scan(&rec.Path, &rec.PositionSec, &rec.DurationSec, &rec.OpenCount,
		&rec.FirstOpenedAt, &rec.LastOpenedAt, &rec.UpdatedAt); err != nil {
		return nil, err
	}
	return &rec, nil
}
