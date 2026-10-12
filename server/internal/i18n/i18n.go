package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// DefaultLang 是请求未声明语言或声明的语言不受支持时的回退语言，可由 SetDefault 覆盖。
var DefaultLang = language.MustParse("zh-CN")

//go:embed locales/*/*.yaml
var localeFS embed.FS

var bundle, catalogs = mustLoad()

// mustLoad 读取 locales/<lang>/*.yaml，支持嵌套 key，展平为点分路径。
func mustLoad() (*goi18n.Bundle, map[string]map[string]string) {
	b := goi18n.NewBundle(DefaultLang)
	all := map[string]map[string]string{}
	err := fs.WalkDir(localeFS, "locales", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		// locales/<lang>/<file>.yaml
		lang := path.Base(path.Dir(p))
		data, err := localeFS.ReadFile(p)
		if err != nil {
			return err
		}
		var nested map[string]any
		if err := yaml.Unmarshal(data, &nested); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		flat := map[string]string{}
		flatten("", nested, flat)
		if all[lang] == nil {
			all[lang] = map[string]string{}
		}
		maps.Copy(all[lang], flat)
		return nil
	})
	if err != nil {
		panic(err)
	}
	for lang, m := range all {
		msgs := make([]*goi18n.Message, 0, len(m))
		for id, other := range m {
			msgs = append(msgs, &goi18n.Message{ID: id, Other: other})
		}
		if err := b.AddMessages(language.MustParse(lang), msgs...); err != nil {
			panic(err)
		}
	}
	return b, all
}

func flatten(prefix string, v any, out map[string]string) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flatten(key, child, out)
		}
	case string:
		out[prefix] = t
	default:
		panic(fmt.Sprintf("i18n: unsupported value type %T at %q", v, prefix))
	}
}

// SetDefault 设置回退语言，lang 必须是已加载的语言目录名（如 zh-CN）。
func SetDefault(lang string) error {
	if _, ok := catalogs[lang]; !ok {
		return fmt.Errorf("i18n: unsupported default language %q, have %v", lang, Langs())
	}
	DefaultLang = language.MustParse(lang)
	return nil
}

// Langs 返回已加载的语言。
func Langs() []string {
	return slices.Sorted(maps.Keys(catalogs))
}

// Has 报告 lang 下是否定义了 id，不做语言回退。
func Has(lang, id string) bool {
	_, ok := catalogs[lang][id]
	return ok
}

type Localizer struct {
	l *goi18n.Localizer
}

// New 按优先级接收语言偏好（语言标签或 Accept-Language 原值），都不支持时用 DefaultLang。
func New(prefs ...string) *Localizer {
	args := make([]string, 0, len(prefs)+1)
	for _, p := range prefs {
		if p != "" {
			args = append(args, p)
		}
	}
	args = append(args, DefaultLang.String())
	return &Localizer{l: goi18n.NewLocalizer(bundle, args...)}
}

// Lookup 翻译 id，没有对应文案时 ok 为 false。
func (l *Localizer) Lookup(id string, data map[string]any) (string, bool) {
	msg, err := l.l.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data})
	if err != nil || msg == "" {
		return "", false
	}
	return msg, true
}

// T 翻译 id，没有对应文案时原样返回 id。
func (l *Localizer) T(id string, data map[string]any) string {
	if msg, ok := l.Lookup(id, data); ok {
		return msg
	}
	return id
}
