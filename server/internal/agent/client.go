package agent

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/pkg/httpclient"
)

var ErrUnavailable = apperr.New(http.StatusBadGateway, "agent.unavailable")

// Client 把电影推荐对话转发给独立的 agent 服务。
type Client struct {
	baseURL string
	http    httpclient.HTTPClient
}

func New(baseURL string) *Client {
	// timeout 为 0：SSE 正文可能很长，由请求 ctx 结束；响应头超时在 httpclient 的默认传输里。
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    httpclient.NewHTTPClient(nil, 1, httpclient.DefaultRetryConditionFunc, 0),
	}
}

type chatRequest struct {
	Messages []Message `json:"messages"`
	UserID   uint64    `json:"userId"`
}

// Message 的 binding 规则禁止客户端传 system 角色，system prompt 只由 agent 侧拼接。
type Message struct {
	Role    string `json:"role" binding:"oneof=user assistant"`
	Content string `json:"content" binding:"required"`
}

// MovieChat 发起对话。调用方负责关闭响应体；2xx 的 body 是 SSE。userID 来自登录态。
func (c *Client) MovieChat(ctx context.Context, messages []Message, userID uint64) (*http.Response, error) {
	if c.baseURL == "" {
		return nil, ErrUnavailable.Wrap(errors.New("agent url is not set"))
	}
	resp, err := c.http.NewRequest(ctx).
		SetHeader("Accept", "text/event-stream").
		SetBody(chatRequest{Messages: messages, UserID: userID}).
		Post(c.baseURL + "/v1/movie/chat")
	if err != nil {
		return nil, ErrUnavailable.Wrap(err)
	}
	return resp, nil
}
