package httpclient

import (
	"net/http"

	"github.com/go-resty/resty/v2"
)

// RetryConditionFunc 决定一次请求失败后要不要重试。
type RetryConditionFunc func(*http.Response, error) bool

func restyRetryConditionFunc(fn RetryConditionFunc) resty.RetryConditionFunc {
	return func(response *resty.Response, err error) bool {
		var raw *http.Response
		if response != nil && response.RawResponse != nil {
			raw = response.RawResponse
		}
		return fn(raw, err)
	}
}

// DefaultRetryConditionFunc 在网络错误或 5xx 时重试。
var DefaultRetryConditionFunc = func(response *http.Response, err error) bool {
	if err != nil || response == nil {
		return true
	}
	return response.StatusCode >= http.StatusInternalServerError
}
