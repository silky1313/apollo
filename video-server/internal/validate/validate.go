package validate

import (
	"errors"
	"reflect"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

var rules = map[string]validator.Func{
	"username": isUsername,
}

// Setup 在 gin 默认校验器上注册自定义规则，需在处理请求前调用一次。
func Setup() error {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return errors.New("gin validator engine is not go-playground/validator")
	}
	v.RegisterTagNameFunc(fieldName)
	for tag, fn := range rules {
		if err := v.RegisterValidation(tag, fn); err != nil {
			return err
		}
	}
	return nil
}

// fieldName 取 json/form 标签名，作为 i18n 的 field.<name> 文案 key。
func fieldName(f reflect.StructField) string {
	for _, tag := range []string{"json", "form"} {
		if name, _, _ := strings.Cut(f.Tag.Get(tag), ","); name != "" && name != "-" {
			return name
		}
	}
	return f.Name
}

// Message 把校验错误翻译成 l 对应语言的提示，多个错误用该语言的分隔符连接。
func Message(errs validator.ValidationErrors, l *i18n.Localizer) string {
	msgs := make([]string, 0, len(errs))
	for _, fe := range errs {
		msgs = append(msgs, fieldMessage(fe, l))
	}
	return strings.Join(msgs, l.T("common.list_separator", nil))
}

// fieldMessage 只用失败的那一条规则。Password 为 `json:"password" binding:"required,min=8,max=128"`，
// 密码太短时 Field() 是 json 名 "password"
// Tag() 是 "min"
// Param() 是等号后的 "8"。
// required、username 没有等号，Param() 为空。
func fieldMessage(fe validator.FieldError, l *i18n.Localizer) string {
	field, ok := l.Lookup("field."+fe.Field(), nil)
	if !ok {
		field = fe.Field()
	}

	param := fe.Param()
	if fe.Tag() == "oneof" {
		param = strings.Join(strings.Fields(param), ", ")
	}
	data := map[string]any{"Field": field, "Param": param}
	if msg, ok := l.Lookup(messageKey(fe), data); ok {
		return msg
	}
	return l.T("validation.invalid", data)
}

// messageKey 区分 min/max 作用在字符串长度、元素个数还是数值上。
func messageKey(fe validator.FieldError) string {
	key := "validation." + fe.Tag()
	switch fe.Tag() {
	case "min", "max":
		switch fe.Kind() {
		case reflect.String:
			return key + ".string"
		case reflect.Slice, reflect.Array, reflect.Map:
			return key + ".items"
		default:
			return key + ".number"
		}
	}
	return key
}

func isUsername(fl validator.FieldLevel) bool {
	return usernamePattern.MatchString(fl.Field().String())
}
