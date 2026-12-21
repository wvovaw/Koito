package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/application/ports"
)

type querier = ports.Querier

type transaction interface {
	querier
	Commit() error
	Rollback() error
}

type txContextKey struct{}

func withTx(ctx context.Context, tx querier) context.Context {
	return context.WithValue(ctx, txContextKey{}, tx)
}

// conn returns the active transaction stored in ctx, or the pool otherwise.
func (s *Sqlite) conn(ctx context.Context) ports.Querier {
	if tx, ok := ctx.Value(txContextKey{}).(ports.Querier); ok && tx != nil {
		return tx
	}
	return s.db
}

type sqlTx struct {
	*sql.Tx
}

type savepointTx struct {
	querier
	ctx  context.Context
	name string
	done bool
}

func (t *savepointTx) Commit() error {
	if t.done {
		return sql.ErrTxDone
	}
	t.done = true
	_, err := t.ExecContext(t.ctx, "RELEASE SAVEPOINT "+t.name)
	return err
}

func (t *savepointTx) Rollback() error {
	if t.done {
		return sql.ErrTxDone
	}
	t.done = true
	if _, err := t.ExecContext(t.ctx, "ROLLBACK TO SAVEPOINT "+t.name); err != nil {
		return err
	}
	_, err := t.ExecContext(t.ctx, "RELEASE SAVEPOINT "+t.name)
	return err
}

// beginTx starts a transaction on the pool, or a nested savepoint when ctx
// already carries an active transaction. This keeps repository methods that
// open their own transaction on the same connection instead of the pool.
func (s *Sqlite) beginTx(ctx context.Context) (transaction, error) {
	if current, ok := ctx.Value(txContextKey{}).(ports.Querier); ok && current != nil {
		name := fmt.Sprintf("koito_sp_%d", s.savepointSeq.Add(1))
		if _, err := current.ExecContext(ctx, "SAVEPOINT "+name); err != nil {
			return nil, err
		}
		return &savepointTx{querier: current, ctx: context.WithoutCancel(ctx), name: name}, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &sqlTx{Tx: tx}, nil
}

// WithinTx implements ports.TxManager. Nested calls use SQLite savepoints.
func (s *Sqlite) WithinTx(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("WithinTx: begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
			return
		}
		if commitErr := tx.Commit(); commitErr != nil {
			err = fmt.Errorf("WithinTx: commit: %w", commitErr)
		}
	}()

	txCtx := withTx(ctx, tx)
	err = fn(txCtx)
	return err
}

// Repositories returns the narrow repository ports implemented by this store.
// When called with a ctx carrying a transaction, repository methods run on it.
func (s *Sqlite) Repositories() ports.Repositories {
	return ports.Repositories{
		Artists:   s,
		Albums:    s,
		Tracks:    s,
		Redirects: s,
		Listens:   s,
		Users:     s,
		Images:    s,
		Exports:   s,
		Data:      s,
	}
}

type sqliteUnitOfWork struct {
	s *Sqlite
}

func (u sqliteUnitOfWork) WithinTx(ctx context.Context, fn func(ctx context.Context, repos ports.Repositories) error) error {
	return u.s.WithinTx(ctx, func(ctx context.Context) error {
		return fn(ctx, u.s.Repositories())
	})
}

// UnitOfWork returns a UnitOfWork backed by this store.
func (s *Sqlite) UnitOfWork() ports.UnitOfWork {
	return sqliteUnitOfWork{s: s}
}

var (
	_ ports.TxManager  = (*Sqlite)(nil)
	_ ports.UnitOfWork = sqliteUnitOfWork{}
	_ transaction      = (*savepointTx)(nil)
	_ transaction      = (*sqlTx)(nil)
)
