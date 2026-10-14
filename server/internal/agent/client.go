package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/pkg/httpclient"
)

var (
	ErrUnavailable = apperr.New(http.StatusBadGateway, "agent.unavailable")
	// ErrBusy 表示这条聊天正在回复。handler 把它映射成 chat.busy。
	ErrBusy = errors.New("chat busy")
)

// Client 把电影推荐对话转发给独立的 agent 服务。
type Client struct {
	baseURL string
	http    httpclient.HTTPClient
}

func New(baseURL string) *Client {
	// timeout 为 0：SSE 正文可能很长，由请求 ctx 结束；响应头超时在 httpclient 的默认传输里。
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		// 不重试：发送失败后再请求会再追加一条 user。
		http: httpclient.NewHTTPClient(nil, 0, nil, 0),
	}
}

type sendRequest struct {
	UserID  uint64 `json:"userId"`
	Content string `json:"content"`
}

// SendMessage 发起一轮对话。调用方负责关闭响应体；2xx 的 body 是 SSE。请求体一次发完。
func (c *Client) SendMessage(ctx context.Context, chatID string, userID uint64, content string) (*http.Response, error) {
	if c.baseURL == "" {
		return nil, ErrUnavailable.Wrap(errors.New("agent url is not set"))
	}
	resp, err := c.http.NewRequest(ctx).
		SetHeader("Accept", "text/event-stream").
		SetBody(sendRequest{UserID: userID, Content: content}).
		Post(c.chatURL(chatID, "/messages"))
	if err != nil {
		return nil, ErrUnavailable.Wrap(err)
	}
	return resp, nil
}

// Messages 读取有正文的 user / assistant。文件不存在时 agent 返回 []。
func (c *Client) Messages(ctx context.Context, chatID string, userID uint64) ([]byte, error) {
	resp, err := c.exchange(ctx, http.MethodGet, c.chatURL(chatID, "/messages")+"?userId="+strconv.FormatUint(userID, 10))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, ErrUnavailable.Wrap(err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, c.statusErr(resp.StatusCode, body)
	}
	return body, nil
}

// DeleteChat 删掉 JSONL。文件不存在也成功；正在回复时返回 ErrBusy。
func (c *Client) DeleteChat(ctx context.Context, chatID string, userID uint64) error {
	resp, err := c.exchange(ctx, http.MethodDelete, c.chatURL(chatID, "")+"?userId="+strconv.FormatUint(userID, 10))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return nil
	}
	return c.statusErr(resp.StatusCode, body)
}

func (c *Client) exchange(ctx context.Context, method, rawURL string) (*http.Response, error) {
	if c.baseURL == "" {
		return nil, ErrUnavailable.Wrap(errors.New("agent url is not set"))
	}
	req := c.http.NewRequest(ctx)
	var (
		resp *http.Response
		err  error
	)
	switch method {
	case http.MethodGet:
		resp, err = req.Get(rawURL)
	case http.MethodDelete:
		resp, err = req.Delete(rawURL)
	default:
		return nil, fmt.Errorf("unsupported method %s", method)
	}
	if err != nil {
		return nil, ErrUnavailable.Wrap(err)
	}
	return resp, nil
}

func (c *Client) chatURL(id, suffix string) string {
	return c.baseURL + "/v1/movie/chats/" + url.PathEscape(id) + suffix
}

func (c *Client) statusErr(status int, body []byte) error {
	if status == http.StatusConflict {
		return ErrBusy
	}
	return ErrUnavailable.Wrap(fmt.Errorf("agent status %d: %s", status, body))
}
