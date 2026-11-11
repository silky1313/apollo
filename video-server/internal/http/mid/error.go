package mid

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/validate"
)

// NotFound 用于 gin.NoRoute。
func NotFound(c *gin.Context) {
	Fail(c, apperr.ErrRouteNotFound)
}

// MethodNotAllowed 用于 gin.NoMethod。
func MethodNotAllowed(c *gin.Context) {
	Fail(c, apperr.ErrMethodNotAllowed)
}

// Fail 登记错误并中止后续 handler，由 Errors 中间件输出响应。
func Fail(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Abort()
}

// Errors 在 handler 结束后把 c.Errors 写成统一的 {code, error} 响应。
// handler 应调用 Fail 登记错误，不要自己写响应体。
func Errors() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 先next的原因是，经过其他路由再处理错误
		//  c.Writer.Written() 判断响应体是否已经写出，已经写出就返回
		c.Next()
		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		// 最后一个错误
		write(c, c.Errors.Last().Err)
	}
}

type errorBody struct {
	Code   string `json:"code"`
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

func write(c *gin.Context, err error) {
	l := Localizer(c)

	// 参数校验错误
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
