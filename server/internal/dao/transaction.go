package dao

import (
	"context"

	gormclient "github.com/silky1313/apollo/server/internal/dao/gorm"
)

type transactor struct {
	client gormclient.Client
}

func (t *transactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return t.client.Transaction(ctx, fn)
}
