package dto

type VideoCollectionDetails struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type VideoCollectionInput struct {
	Name string
	Path string
}
