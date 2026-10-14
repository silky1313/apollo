// Package httpclient 是出站 HTTP 客户端，带重试，并把原始响应体留给调用方。
package httpclient

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
)

// HTTPClient 按请求创建 HTTPRequest，底层连接池在多次请求之间复用。
type HTTPClient interface {
	NewRequest(ctx context.Context) HTTPRequest
}

// HTTPRequest 是单次请求。SetBody 对 struct/map/slice 会按 JSON 编码并带上 Content-Type。
type HTTPRequest interface {
	SetHeader(header, value string) HTTPRequest
	SetHeaders(headers map[string]string) HTTPRequest
	SetBody(body any) HTTPRequest
	Head(url string) (*http.Response, error)
	Get(url string) (*http.Response, error)
	Post(url string) (*http.Response, error)
	Delete(url string) (*http.Response, error)
}

type defaultClient struct {
	client *resty.Client
}

// NewHTTPClient 创建客户端。timeout 是整次请求（含读 body）的上限，0 表示不限制。
// transport 为 nil 时用默认传输：只对响应头设超时，避免截断 SSE 这类长响应。
func NewHTTPClient(transport http.RoundTripper, retryCount int, retryConditionFunc RetryConditionFunc, timeout time.Duration) HTTPClient {
	if transport == nil {
		transport = defaultTransport()
	}
	client := resty.New().
		SetTransport(transport).
		SetRetryCount(retryCount).
		SetTimeout(timeout).
		SetCloseConnection(false)
	if retryConditionFunc != nil {
		client.AddRetryCondition(restyRetryConditionFunc(retryConditionFunc))
	}
	return &defaultClient{client: client}
}

// defaultTransport 在默认连接池上补响应头超时。正文读多久由请求 ctx 决定。
func defaultTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 8
	t.ResponseHeaderTimeout = 30 * time.Second
	return t
}

// NewRequest 每次请求单独创建。不解析 body，避免 resty 把 SSE 或大响应读进内存后 RawResponse.Body 变空。
func (c *defaultClient) NewRequest(ctx context.Context) HTTPRequest {
	return &defaultRequest{request: c.client.R().SetContext(ctx).SetDoNotParseResponse(true)}
}

type defaultRequest struct {
	request *resty.Request
}

func (r *defaultRequest) SetHeader(header, value string) HTTPRequest {
	r.request.SetHeader(header, value)
	return r
}

func (r *defaultRequest) SetHeaders(headers map[string]string) HTTPRequest {
	r.request.SetHeaders(headers)
	return r
}

func (r *defaultRequest) SetBody(body any) HTTPRequest {
	r.request.SetBody(body)
	return r
}

func (r *defaultRequest) Head(url string) (*http.Response, error) {
	resp, err := r.request.Head(url)
	return rawResponse(resp, err)
}

func (r *defaultRequest) Get(url string) (*http.Response, error) {
	resp, err := r.request.Get(url)
	return rawResponse(resp, err)
}

func (r *defaultRequest) Post(url string) (*http.Response, error) {
	resp, err := r.request.Post(url)
	return rawResponse(resp, err)
}

func (r *defaultRequest) Delete(url string) (*http.Response, error) {
	resp, err := r.request.Delete(url)
	return rawResponse(resp, err)
}

func rawResponse(resp *resty.Response, err error) (*http.Response, error) {
	if err != nil {
		closeRaw(resp)
		return nil, err
	}
	if resp == nil || resp.RawResponse == nil {
		return nil, errors.New("empty http response")
	}
	return resp.RawResponse, nil
}

func closeRaw(resp *resty.Response) {
	if resp == nil || resp.RawResponse == nil || resp.RawResponse.Body == nil {
		return
	}
	_ = resp.RawResponse.Body.Close()
}
