package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/dto"
	"github.com/silky1313/apollo/video-server/internal/http/apperr"
	"github.com/silky1313/apollo/video-server/internal/http/mid"
)

func (h *Handler) Register(c *gin.Context) {
	var req dto.RegisterRequest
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
	var req dto.LoginRequest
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
	mid.ClearCookie(c)
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	u, err := h.users.Get(c.Request.Context(), mid.UserID(c))
	if errors.Is(err, apperr.ErrUserNotFound) {
		// token 有效但账号已删除，清掉 cookie 让前端回到登录页。
		mid.ClearCookie(c)
		mid.Fail(c, apperr.ErrUnauthorized.Wrap(err))
		return
	}
	if err != nil {
		mid.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (h *Handler) signIn(c *gin.Context, u *dto.UserResult) {
	token, err := mid.Generate(h.cfg.Auth.JWTSecret, h.cfg.Auth.JWTTTL, u.ID)
	if err != nil {
		mid.Fail(c, err)
		return
	}
	mid.SetCookie(c, token, h.cfg.Auth.JWTTTL)
	c.JSON(http.StatusOK, u)
}
