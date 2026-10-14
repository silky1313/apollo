package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/chat"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/sirupsen/logrus"
)

type messageRequest struct {
	Content string `json:"content" binding:"required"`
}

type chatIDResponse struct {
	ID string `json:"id"`
}

func (h *Handler) CreateChat(c *gin.Context) {
	ch, err := h.chats.Create(c.Request.Context(), auth.UserID(c))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, chatIDResponse{ID: ch.ID})
}

func (h *Handler) ListChats(c *gin.Context) {
	list, err := h.chats.List(c.Request.Context(), auth.UserID(c))
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *Handler) GetChat(c *gin.Context) {
	id, ok := pathChatID(c)
	if !ok {
		return
	}
	userID := auth.UserID(c)
	if _, err := h.chats.Get(c.Request.Context(), userID, id); err != nil {
		mid.Fail(c, err)
		return
	}
	body, err := h.agent.Messages(c.Request.Context(), id, userID)
	if err != nil {
		mid.Fail(c, agentErr(err))
		return
	}
	c.Data(http.StatusOK, "application/json", body)
}

func (h *Handler) DeleteChat(c *gin.Context) {
	id, ok := pathChatID(c)
	if !ok {
		return
	}
	userID := auth.UserID(c)
	if _, err := h.chats.Get(c.Request.Context(), userID, id); err != nil {
		mid.Fail(c, err)
		return
	}
	// 先删文件再删行。文件已去掉但删行失败时留下空页，再删一次即可。
	if err := h.agent.DeleteChat(c.Request.Context(), id, userID); err != nil {
		mid.Fail(c, agentErr(err))
		return
	}
	if err := h.chats.Delete(c.Request.Context(), userID, id); err != nil {
		mid.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) SendChatMessage(c *gin.Context) {
	id, ok := pathChatID(c)
	if !ok {
		return
	}
	var req messageRequest
	if !bindJSON(c, &req) {
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		mid.Fail(c, apperr.ErrInvalidParams)
		return
	}
	userID := auth.UserID(c)
	if err := h.chats.PrepareSend(c.Request.Context(), userID, id, content); err != nil {
		mid.Fail(c, err)
		return
	}
	resp, err := h.agent.SendMessage(c.Request.Context(), id, userID, content)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusConflict {
			mid.Fail(c, chat.ErrBusy)
			return
		}
		mid.Fail(c, agent.ErrUnavailable.Wrap(errStatus(resp)))
		return
	}
	// 只有读到 [DONE] 才刷新 updated_at。连接中途断开时不更新。
	if proxySSE(c, resp) {
		if err := h.chats.Touch(context.WithoutCancel(c.Request.Context()), userID, id); err != nil {
			logrus.WithError(err).WithField("chat_id", id).Error("touch chat")
		}
	}
}

func pathChatID(c *gin.Context) (string, bool) {
	id := c.Param("id")
	if !chat.ValidID(id) {
		mid.Fail(c, chat.ErrNotFound)
		return "", false
	}
	return id, true
}

func agentErr(err error) error {
	if errors.Is(err, agent.ErrBusy) {
		return chat.ErrBusy
	}
	return err
}

func errStatus(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("agent status %d: %s", resp.StatusCode, body)
}

const sseDoneMarker = "data: [DONE]\n"

func consumeSSE(tail, chunk []byte) (next []byte, done bool) {
	buf := make([]byte, 0, len(tail)+len(chunk))
	buf = append(buf, tail...)
	buf = append(buf, chunk...)
	if bytes.Contains(buf, []byte(sseDoneMarker)) {
		return nil, true
	}
	keep := len(sseDoneMarker) - 1
	if len(buf) > keep {
		buf = append([]byte(nil), buf[len(buf)-keep:]...)
	}
	return buf, false
}

func proxySSE(c *gin.Context, resp *http.Response) bool {
	defer resp.Body.Close()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	buf := make([]byte, 4096)
	var tail []byte
	done := false
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if !done {
				tail, done = consumeSSE(tail, buf[:n])
			}
			if _, werr := c.Writer.Write(buf[:n]); werr != nil {
				return done
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return done
		}
	}
}
