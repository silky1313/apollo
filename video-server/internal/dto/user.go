package dto

type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=2,max=32,username"`
	Password string `json:"password" binding:"required,min=8,max=128"`
}

// LoginRequest 不校验格式，避免规则收紧后老账号无法登录。
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type UserResult struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
}

type VerifyAuthResponse struct {
	UserID uint64 `json:"userId"`
}
