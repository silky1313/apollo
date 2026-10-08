package handler

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/scanner"
)

type chatRequest struct {
	Messages []agent.Message `json:"messages" binding:"min=1,dive" label:"消息列表"`
}

func (h *Handler) MovieChat(c *gin.Context) {
	var req chatRequest
	if !bindJSON(c, &req) {
		return
	}

	contextInfo := h.buildVideoContext() + h.history.WatchContext(c.Request.Context(), auth.UserID(c))
	resp, err := h.agent.MovieChat(c.Request.Context(), req.Messages, contextInfo)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "agent unavailable"})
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

func (h *Handler) buildVideoContext() string {
	var sb strings.Builder
	sb.WriteString("用户的视频库包含以下文件：\n\n")

	for _, folder := range h.cfg.Video.Folders {
		sb.WriteString(fmt.Sprintf("【%s】(%s):\n", folder.Name, folder.Path))
		files, err := scanner.ScanDir(folder.Path, "", scanner.FileTypeVideo)
		if err != nil {
			sb.WriteString("  (无法读取)\n")
			continue
		}
		if len(files) == 0 {
			sb.WriteString("  (空)\n")
			continue
		}
		for _, f := range files {
			if f.IsDir {
				sb.WriteString(fmt.Sprintf("  📁 %s\n", f.Name))
			} else {
				sb.WriteString(fmt.Sprintf("  🎬 %s (%.1f MB)\n", f.Name, float64(f.Size)/(1024*1024)))
			}
		}
		sb.WriteString("\n")
	}

	return sb.String()
}
