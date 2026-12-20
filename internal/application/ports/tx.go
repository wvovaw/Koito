package ports

import "context"

// TxManager defines a transactional boundary for application use cases.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// PassthroughTxManager runs callbacks without opening a database transaction.
//
// shortcut: there is no real transactional boundary until the sqlite UnitOfWork
// lands in T63/T64; callers keep the current per-repository transaction behavior.
type PassthroughTxManager struct{}

func (PassthroughTxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
