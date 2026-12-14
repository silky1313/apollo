package dto

type UserMemoryQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
}

type DeleteUserMemoryQuery struct {
	UserID uint64 `form:"userId" binding:"required"`
	Topic  string `form:"topic" binding:"required"`
}

type SaveUserMemoryRequest struct {
	UserID  uint64 `json:"userId" binding:"required"`
	Topic   string `json:"topic" binding:"required"`
	Content string `json:"content" binding:"required"`
}

type SaveUserMemoryParams struct {
	UserID  uint64
	Topic   string
	Content string
}

type UserMemoryResult struct {
	Topic   string `json:"topic"`
	Content string `json:"content"`
}
