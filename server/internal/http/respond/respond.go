package respond

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/http/i18n"
	"github.com/silky/apollo/server/internal/validate"
)

const localizerKey = "apollo.localizer"

// I18n 按 ?lang= 优先、其次 Accept-Language 选择本次请求的语言。
func I18n() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(localizerKey, i18n.New(c.Query("lang"), c.GetHeader("Accept-Language")))
		c.Next()
	}
}

// Errors 在 handler 结束后把 c.Errors 写成统一的 {code, error} 响应。
// handler 应调用 Fail 登记错误，不要自己写响应体。
func Errors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		write(c, c.Errors.Last().Err)
	}
}

func Localizer(c *gin.Context) *i18n.Localizer {
	if v, ok := c.Get(localizerKey); ok {
		return v.(*i18n.Localizer)
	}
	return i18n.New(c.GetHeader("Accept-Language"))
}

// Fail 登记错误并中止后续 handler，由 Errors 中间件输出响应。
func Fail(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Abort()
}

// NotFound 用于 gin.NoRoute。
func NotFound(c *gin.Context) {
	Fail(c, apperr.ErrRouteNotFound)
}

// MethodNotAllowed 用于 gin.NoMethod。
func MethodNotAllowed(c *gin.Context) {
	Fail(c, apperr.ErrMethodNotAllowed)
}

type errorBody struct {
	Code   string `json:"code"`
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

func write(c *gin.Context, err error) {
	l := Localizer(c)

	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		e := apperr.ErrInvalidParams
		c.AbortWithStatusJSON(e.Status, errorBody{Code: e.Code, Error: validate.Message(verrs, l)})
		return
	}

	switch {
	case errors.Is(err, context.Canceled):
		err = apperr.ErrCanceled.Wrap(err)
	case errors.Is(err, context.DeadlineExceeded):
		err = apperr.ErrTimeout.Wrap(err)
	}

	var e *apperr.Error
	if !errors.As(err, &e) {
		e = apperr.ErrInternal.Wrap(err)
	}

	body := errorBody{Code: e.Code, Error: l.T(e.Code, e.Data)}
	if gin.Mode() == gin.DebugMode {
		if cause := errors.Unwrap(e); cause != nil {
			body.Detail = cause.Error()
		} else if e.Code == apperr.ErrInternal.Code && err != nil && !errors.Is(err, e) {
			body.Detail = err.Error()
		}
	}
	c.AbortWithStatusJSON(e.Status, body)
}
