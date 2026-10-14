package handler

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/http/apperr"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/silky/apollo/server/internal/scanner"
)

var errAgentToken = apperr.New(http.StatusUnauthorized, "agent.unauthorized")

type searchQuery struct {
	Query string `form:"query" binding:"required,min=1"`
	Limit int    `form:"limit"`
}

type userIDQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
}

// 空口令一律拒绝，避免未配置时 Bearer 空串对上空串。
func requireAgentToken(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || !agentTokenOK(token, got) {
			mid.Fail(c, errAgentToken)
			return
		}
		c.Next()
	}
}

func agentTokenOK(want, got string) bool {
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func (h *Handler) SearchAgentVideos(c *gin.Context) {
	var q searchQuery
	if !bindQuery(c, &q) {
		return
	}
	hits, err := scanner.SearchVideos(h.cfg.Video.Folders, q.Query, q.Limit)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, hits)
}

func (h *Handler) AgentHistory(c *gin.Context) {
	var q userIDQuery
	if !bindQuery(c, &q) {
		return
	}
	out, err := h.history.AgentHistory(c.Request.Context(), q.UserID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
