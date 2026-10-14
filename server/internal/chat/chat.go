package chat

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/silky/apollo/server/internal/http/apperr"
	"gorm.io/gorm"
)

var (
	ErrNotFound = apperr.New(http.StatusNotFound, "chat.not_found")
	ErrBusy     = apperr.New(http.StatusConflict, "chat.busy")
)

// 空标题取去掉首尾空白后的前 40 个字符，列宽是 80。
const titleRunes = 40

var idPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Chat struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	UserID    uint64    `json:"-"`
	Title     string    `json:"title"`
	CreatedAt time.Time `gorm:"<-:false" json:"createdAt"`
	UpdatedAt time.Time `gorm:"<-:false" json:"updatedAt"`
}

func (Chat) TableName() string { return "chats" }

func ValidID(id string) bool { return idPattern.MatchString(id) }

func TitleFrom(content string) string {
	r := []rune(strings.TrimSpace(content))
	if len(r) > titleRunes {
		r = r[:titleRunes]
	}
	return string(r)
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

type Repo struct {
	db *gorm.DB
}

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

var dbNow = gorm.Expr("CURRENT_TIMESTAMP(3)")

func (r *Repo) Create(ctx context.Context, userID uint64) (*Chat, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	ch := Chat{ID: id, UserID: userID}
	if err := r.db.WithContext(ctx).Create(&ch).Error; err != nil {
		return nil, err
	}
	return r.Get(ctx, userID, id)
}

func (r *Repo) List(ctx context.Context, userID uint64) ([]Chat, error) {
	out := make([]Chat, 0)
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("updated_at DESC").Find(&out).Error
	return out, err
}

func (r *Repo) Get(ctx context.Context, userID uint64, id string) (*Chat, error) {
	var ch Chat
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Take(&ch).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

func (r *Repo) SetTitle(ctx context.Context, userID uint64, id, title string) error {
	return r.db.WithContext(ctx).Model(&Chat{}).
		Where("id = ? AND user_id = ? AND title = ?", id, userID, "").
		Updates(map[string]any{"title": title, "updated_at": dbNow}).Error
}

func (r *Repo) Touch(ctx context.Context, userID uint64, id string) error {
	return r.db.WithContext(ctx).Model(&Chat{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("updated_at", dbNow).Error
}

func (r *Repo) Delete(ctx context.Context, userID uint64, id string) error {
	res := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&Chat{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
