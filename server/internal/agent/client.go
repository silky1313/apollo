package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Message 的 binding 规则禁止客户端传 system 角色，system prompt 只由 agent 侧拼接。
type Message struct {
	Role    string `json:"role" binding:"oneof=user assistant" label:"角色"`
	Content string `json:"content" binding:"required" label:"内容"`
}

// Client 把电影推荐对话转发给独立的 agent 服务。
type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{}}
}

type chatRequest struct {
	Messages []Message `json:"messages"`
	Context  string    `json:"context"`
}

// MovieChat 发起对话。调用方负责关闭响应体；2xx 的 body 是 SSE。
func (c *Client) MovieChat(ctx context.Context, messages []Message, contextInfo string) (*http.Response, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("agent url is not set")
	}
	body, err := json.Marshal(chatRequest{Messages: messages, Context: contextInfo})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/movie/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	return c.http.Do(req)
}
