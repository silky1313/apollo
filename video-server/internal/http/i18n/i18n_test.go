package i18n

import (
	"maps"
	"os"
	"slices"
	"testing"
)

func TestMain(m *testing.M) {
	if err := Load("../../../../locales"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestCatalogsHaveSameKeys(t *testing.T) {
	def := DefaultLang.String()
	want := slices.Sorted(maps.Keys(catalogs[def]))
	for _, lang := range Langs() {
		if got := slices.Sorted(maps.Keys(catalogs[lang])); !slices.Equal(got, want) {
			t.Errorf("%s keys differ from %s:\n got  %v\n want %v", lang, def, got, want)
		}
	}
}

func TestNegotiate(t *testing.T) {
	cases := []struct {
		prefs []string
		want  string
	}{
		{nil, "用户名已存在"},
		{[]string{"zh-CN,zh;q=0.9,en;q=0.8"}, "用户名已存在"},
		{[]string{"en-US,en;q=0.9"}, "Username is already taken"},
		{[]string{"ja-JP"}, "用户名已存在"},
		{[]string{"en", "zh-CN"}, "Username is already taken"},
		{[]string{"", "en-GB"}, "Username is already taken"},
	}
	for _, c := range cases {
		if got := New(c.prefs...).T("user.username_taken", nil); got != c.want {
			t.Errorf("New(%q) = %q, want %q", c.prefs, got, c.want)
		}
	}
}

func TestTemplateAndMissing(t *testing.T) {
	l := New("en-US")
	if got := l.T("media.folder_not_found", map[string]any{"Folder": "电影"}); got != `Folder "电影" not found` {
		t.Errorf("template = %q", got)
	}
	if got := l.T("no.such.key", nil); got != "no.such.key" {
		t.Errorf("missing = %q", got)
	}
}

func TestSetDefault(t *testing.T) {
	prev := DefaultLang
	t.Cleanup(func() { DefaultLang = prev })

	if err := SetDefault("en-US"); err != nil {
		t.Fatal(err)
	}
	if got := New().T("user.username_taken", nil); got != "Username is already taken" {
		t.Errorf("default en-US = %q", got)
	}
	if err := SetDefault("ja-JP"); err == nil {
		t.Fatal("expected error for unsupported language")
	}
}
