package apperr_test

import (
	"os"
	"testing"

	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
)

func TestMain(m *testing.M) {
	if err := i18n.Load("../../../../locales"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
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
