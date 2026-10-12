package apperr

import (
	"maps"
	"net/http"
	"slices"
)

// Error 是可以返回给客户端的业务错误，Code 同时是 i18n 文案 key。
type Error struct {
	// Status 是返回给客户端的 HTTP 状态码。
	Status int
	// Code 是响应里的稳定错误码，供前端按码分支；同时作为 i18n 文案 key。
	Code string
	// Data 是文案模板参数，如 {{.Folder}}，由 With 设置。
	Data map[string]any
	// cause 是底层原因，由 Wrap 设置，只进日志和 debug detail，不返回给客户端。
	cause error
}

var registry = map[string]*Error{}

// StatusCanceled 是 nginx 约定的「客户端断开」状态码。
const StatusCanceled = 499

var (
	ErrInternal         = New(http.StatusInternalServerError, "common.internal")
	ErrInvalidBody      = New(http.StatusBadRequest, "common.invalid_body")
	ErrInvalidParams    = New(http.StatusBadRequest, "common.invalid_params")
	ErrCanceled         = New(StatusCanceled, "common.canceled")
	ErrTimeout          = New(http.StatusGatewayTimeout, "common.timeout")
	ErrRouteNotFound    = New(http.StatusNotFound, "common.route_not_found")
	ErrMethodNotAllowed = New(http.StatusMethodNotAllowed, "common.method_not_allowed")
)

// New 定义哨兵错误，只应在包级变量初始化时调用。
func New(status int, code string) *Error {
	if _, dup := registry[code]; dup {
		panic("apperr: duplicate code " + code)
	}
	e := &Error{Status: status, Code: code}
	registry[code] = e
	return e
}

// Codes 返回所有已定义的错误码，供测试校验各语言文案齐全。
func Codes() []string {
	return slices.Sorted(maps.Keys(registry))
}

func (e *Error) Error() string {
	if e.cause != nil {
		return e.Code + ": " + e.cause.Error()
	}
	return e.Code
}

func (e *Error) Unwrap() error { return e.cause }

// Is 按 Code 匹配，With/Wrap 派生的副本仍能 errors.Is 到哨兵错误。
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// With 返回带模板参数的副本。
func (e *Error) With(key string, val any) *Error {
	cp := *e
	cp.Data = maps.Clone(e.Data)
	if cp.Data == nil {
		cp.Data = map[string]any{}
	}
	cp.Data[key] = val
	return &cp
}

// Wrap 返回带底层原因的副本，原因只进日志，不返回给客户端。
func (e *Error) Wrap(cause error) *Error {
	cp := *e
	cp.cause = cause
	return &cp
}
