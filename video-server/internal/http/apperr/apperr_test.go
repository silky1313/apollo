package apperr_test

import (
	"os"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
	"github.com/silky1313/apollo/video-server/internal/service"
)

func TestMain(m *testing.M) {
	if err := i18n.Load("../../../../locales"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// 拉齐各包的哨兵错误注册后再对照文案表。
var _ = []*apperr.Error{
	mid.ErrUnauthorized, mid.ErrAgentUnauthorized,
	service.ErrUserNotFound, service.ErrUsernameTaken, service.ErrBadCredentials,
	service.ErrHistoryNotFound, service.ErrPositionOutOfRange,
	service.ErrVideoCollectionNotFound, service.ErrVideoCollectionNameTaken,
	service.ErrVideoCollectionInvalidName, service.ErrVideoCollectionInvalidPath,
	service.ErrFolderNotFound, service.ErrPathForbidden, service.ErrNotVideo, service.ErrNotSubtitle, service.ErrFileNotFound,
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
