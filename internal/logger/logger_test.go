package logger

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestNewUsesInjectedLevel(t *testing.T) {
	debug := New(int(zerolog.DebugLevel))
	require.Equal(t, zerolog.DebugLevel, debug.GetLevel())

	warn := New(int(zerolog.WarnLevel))
	require.Equal(t, zerolog.WarnLevel, warn.GetLevel())
}

func TestNewInstancesAreIndependent(t *testing.T) {
	first := New(int(zerolog.DebugLevel))
	second := New(int(zerolog.ErrorLevel))

	require.Equal(t, zerolog.DebugLevel, first.GetLevel())
	require.Equal(t, zerolog.ErrorLevel, second.GetLevel())
	require.NotSame(t, first, second)
}

func TestNewContextAndFromContext(t *testing.T) {
	l := New(int(zerolog.WarnLevel))
	ctx := NewContext(l)

	require.Same(t, l, FromContext(ctx))
}

func TestInjectAndFromContext(t *testing.T) {
	l := New(int(zerolog.WarnLevel))
	req := httptest.NewRequest("GET", "/", nil)

	req = Inject(req, l)

	require.Same(t, l, FromContext(req.Context()))
}

func TestFromContextFallsBackWhenMissing(t *testing.T) {
	fallback := FromContext(context.Background())
	require.NotNil(t, fallback)
}
