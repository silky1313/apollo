package chat

import "context"

// Service 管聊天页。正文在 agent 的 JSONL 里，这里不解析。
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, userID uint64) (*Chat, error) {
	return s.repo.Create(ctx, userID)
}

func (s *Service) List(ctx context.Context, userID uint64) ([]Chat, error) {
	return s.repo.List(ctx, userID)
}

func (s *Service) Get(ctx context.Context, userID uint64, id string) (*Chat, error) {
	return s.repo.Get(ctx, userID, id)
}

// PrepareSend 确认这页属于该用户。标题为空时写成这句的前 40 个字符。
func (s *Service) PrepareSend(ctx context.Context, userID uint64, id, content string) error {
	ch, err := s.repo.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if ch.Title != "" {
		return nil
	}
	return s.repo.SetTitle(ctx, userID, id, TitleFrom(content))
}

func (s *Service) Touch(ctx context.Context, userID uint64, id string) error {
	return s.repo.Touch(ctx, userID, id)
}

func (s *Service) Delete(ctx context.Context, userID uint64, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
