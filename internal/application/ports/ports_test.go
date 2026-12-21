package ports_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application/ports"
)

var (
	_ ports.Querier = (*sql.DB)(nil)
	_ ports.Querier = (*sql.Tx)(nil)
)

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}

func TestSystemClockNow(t *testing.T) {
	clock := ports.SystemClock{}

	before := time.Now()
	got := clock.Now()
	after := time.Now()

	assert.False(t, got.Before(before))
	assert.False(t, got.After(after))
}

func TestFakeClockImplementsPort(t *testing.T) {
	fixed := time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC)
	var clock ports.Clock = fakeClock{now: fixed}

	assert.Equal(t, fixed, clock.Now())
}

func TestPassthroughTxManagerRunsCallbackWithContext(t *testing.T) {
	type ctxKey struct{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "value")
	tx := ports.PassthroughTxManager{}
	called := false

	err := tx.WithinTx(ctx, func(got context.Context) error {
		called = true
		assert.Equal(t, ctx, got)
		assert.Equal(t, "value", got.Value(ctxKey{}))
		return nil
	})

	require.NoError(t, err)
	assert.True(t, called)
}

func TestPassthroughTxManagerPropagatesError(t *testing.T) {
	want := errors.New("boom")
	tx := ports.PassthroughTxManager{}

	err := tx.WithinTx(context.Background(), func(context.Context) error {
		return want
	})

	require.ErrorIs(t, err, want)
}
