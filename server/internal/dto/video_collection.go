package dto

type CreateVideoCollectionRequest struct {
	Name string `json:"name" binding:"required,max=128"`
	Path string `json:"path" binding:"required,max=1024"`
}

type UpdateVideoCollectionRequest struct {
	Name string `json:"name" binding:"required,max=128"`
	Path string `json:"path" binding:"required,max=1024"`
}

type CreateVideoCollectionParams struct {
	Name string
	Path string
}

type UpdateVideoCollectionParams struct {
	Name string
	Path string
}

type VideoCollectionResult struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type VideoCollectionNameResult struct {
	Name string `json:"name"`
}
