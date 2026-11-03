package service

import "context"

type transactor interface {
	WithinTransaction(context.Context, func(context.Context) error) error
}
