package handler

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/http/mid"
)

type chatRequest struct {
	Messages []agent.Message `json:"messages" binding:"min=1,dive"`
}

func (h *Handler) MovieChat(c *gin.Context) {
	var req chatRequest
	if !bindJSON(c, &req) {
		return
	}

	resp, err := h.agent.MovieChat(c.Request.Context(), req.Messages, auth.UserID(c))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	proxyAgent(c, resp)
}

func proxyAgent(c *gin.Context, resp *http.Response) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		contentType := resp.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/json"
		}
		c.Data(resp.StatusCode, contentType, body)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := c.Writer.Write(buf[:n]); werr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
