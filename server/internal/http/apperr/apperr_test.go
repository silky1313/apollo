package apperr_test

import (
	"testing"

	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/chat"
	"github.com/silky/apollo/server/internal/history"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/http/i18n"
	"github.com/silky/apollo/server/internal/scanner"
	"github.com/silky/apollo/server/internal/user"
)

// 拉齐各包的哨兵错误注册后再对照文案表。
var _ = []*apperr.Error{
	auth.ErrUnauthorized,
	user.ErrNotFound, user.ErrUsernameTaken, user.ErrBadCredentials,
	history.ErrNotFound, history.ErrPositionOutOfRange,
	chat.ErrNotFound, chat.ErrBusy,
	scanner.ErrFolderNotFound, scanner.ErrPathForbidden, scanner.ErrNotVideo, scanner.ErrNotSubtitle, scanner.ErrFileNotFound,
	agent.ErrUnavailable,
}

func TestCodesHaveTranslations(t *testing.T) {
	for _, lang := range i18n.Langs() {
		for _, code := range apperr.Codes() {
			if !i18n.Has(lang, code) {
				t.Errorf("%s missing translation for %s", lang, code)
			}
		}
	}
}
