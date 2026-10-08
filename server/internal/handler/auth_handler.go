package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/user"
)

type registerRequest struct {
	Username string `json:"username" binding:"required,min=2,max=32,username" label:"用户名"`
	Password string `json:"password" binding:"required,min=8,maxbytes=72" label:"密码"`
}

// loginRequest 不校验格式，避免规则收紧后老账号无法登录。
type loginRequest struct {
	Username string `json:"username" binding:"required" label:"用户名"`
	Password string `json:"password" binding:"required" label:"密码"`
}

type userResponse struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if !bindJSON(c, &req) {
		return
	}

	u, err := h.users.Register(c.Request.Context(), req.Username, req.Password)
	if errors.Is(err, user.ErrUsernameTaken) {
		c.JSON(http.StatusConflict, gin.H{"error": "用户名已存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create user"})
		return
	}

	h.signIn(c, u)
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if !bindJSON(c, &req) {
		return
	}

	u, err := h.users.Login(c.Request.Context(), req.Username, req.Password)
	if errors.Is(err, user.ErrBadCredentials) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
		return
	}

	h.signIn(c, u)
}

func (h *Handler) Logout(c *gin.Context) {
	auth.ClearCookie(c)
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	u, err := h.users.Get(c.Request.Context(), auth.UserID(c))
	if errors.Is(err, user.ErrNotFound) {
		auth.ClearCookie(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load user"})
		return
	}
	c.JSON(http.StatusOK, userResponse{ID: u.ID, Username: u.Username})
}

func (h *Handler) signIn(c *gin.Context, u *user.User) {
	token, err := auth.Generate(h.cfg.Auth.JWTSecret, h.cfg.Auth.JWTTTL, u.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}
	auth.SetCookie(c, token, h.cfg.Auth.JWTTTL)
	c.JSON(http.StatusOK, userResponse{ID: u.ID, Username: u.Username})
}
