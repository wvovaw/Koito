package ports

import (
	"context"
	"database/sql"
)

// Querier is the SQL execution surface shared by the connection pool and
// transaction-scoped repository implementations.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// TxManager defines a transactional boundary for application use cases. The
// implementation exposes the active Querier through ctx to repositories.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// UnitOfWork runs fn inside a single transaction and provides repository ports
// bound to it. Repository methods must receive the callback ctx so they run on
// the transaction rather than on the connection pool.
type UnitOfWork interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, repos Repositories) error) error
}

// PassthroughTxManager runs callbacks without opening a database transaction.
// It is intended for unit tests that do not need a real transactional boundary.
type PassthroughTxManager struct{}

func (PassthroughTxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
