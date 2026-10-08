package validate

import (
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/locales/zh"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	zhtrans "github.com/go-playground/validator/v10/translations/zh"
)

const invalidBody = "invalid request body"

var (
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

	trans ut.Translator
)

type rule struct {
	fn  validator.Func
	msg string
}

var rules = map[string]rule{
	"username": {fn: isUsername, msg: "{0}只能包含字母、数字或下划线"},
	// max 按字符计数；bcrypt 只取前 72 字节，需要按字节限长。
	"maxbytes": {fn: maxBytes, msg: "{0}不能超过{1}字节"},
}

// Setup 在 gin 默认校验器上注册自定义规则和中文提示，需在处理请求前调用一次。
func Setup() error {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return errors.New("gin validator engine is not go-playground/validator")
	}
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		if label := f.Tag.Get("label"); label != "" {
			return label
		}
		return f.Name
	})

	trans, _ = ut.New(zh.New()).GetTranslator("zh")
	if err := zhtrans.RegisterDefaultTranslations(v, trans); err != nil {
		return err
	}
	for tag, r := range rules {
		if err := v.RegisterValidation(tag, r.fn); err != nil {
			return err
		}
		if err := v.RegisterTranslation(tag, trans,
			func(t ut.Translator) error { return t.Add(tag, r.msg, true) },
			func(t ut.Translator, fe validator.FieldError) string {
				msg, _ := t.T(tag, fe.Field(), fe.Param())
				return msg
			},
		); err != nil {
			return err
		}
	}
	return nil
}

// Message 把 ShouldBind 的错误转成可直接返回给用户的提示。
func Message(err error) string {
	var errs validator.ValidationErrors
	if !errors.As(err, &errs) || trans == nil {
		return invalidBody
	}
	msgs := make([]string, 0, len(errs))
	for _, fe := range errs {
		msgs = append(msgs, fe.Translate(trans))
	}
	return strings.Join(msgs, "；")
}

func isUsername(fl validator.FieldLevel) bool {
	return usernamePattern.MatchString(fl.Field().String())
}

func maxBytes(fl validator.FieldLevel) bool {
	n, err := strconv.Atoi(fl.Param())
	if err != nil {
		panic("maxbytes: invalid param " + fl.Param())
	}
	return len(fl.Field().String()) <= n
}
