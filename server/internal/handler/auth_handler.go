package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/auth"
	"github.com/silky/apollo/server/internal/http/mid"
	"github.com/silky/apollo/server/internal/service"
)

type registerRequest struct {
	Username string `json:"username" binding:"required,min=2,max=32,username"`
	Password string `json:"password" binding:"required,min=8,max=128"`
}

// loginRequest 不校验格式，避免规则收紧后老账号无法登录。
type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type userResponse struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
}

type verifyAuthResponse struct {
	UserID uint64 `json:"userId"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if !bindJSON(c, &req) {
		return
	}

	u, err := h.users.Register(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		mid.Fail(c, err)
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
	if err != nil {
		mid.Fail(c, err)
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
	if errors.Is(err, service.ErrUserNotFound) {
		// token 有效但账号已删除，清掉 cookie 让前端回到登录页。
		auth.ClearCookie(c)
		mid.Fail(c, auth.ErrUnauthorized.Wrap(err))
		return
	}
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, userResponse{ID: u.ID, Username: u.Username})
}

func (h *Handler) VerifyAuth(c *gin.Context) {
	userID := auth.UserID(c)
	if _, err := h.users.Get(c.Request.Context(), userID); err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			mid.Fail(c, auth.ErrUnauthorized.Wrap(err))
			return
		}
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, verifyAuthResponse{UserID: userID})
}

func (h *Handler) signIn(c *gin.Context, u *service.User) {
	token, err := auth.Generate(h.cfg.Auth.JWTSecret, h.cfg.Auth.JWTTTL, u.ID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	auth.SetCookie(c, token, h.cfg.Auth.JWTTTL)
	c.JSON(http.StatusOK, userResponse{ID: u.ID, Username: u.Username})
}
