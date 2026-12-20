package logger

import (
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

func TestInitUsesInjectedLevel(t *testing.T) {
	prev := *Get()
	t.Cleanup(func() { *Get() = prev })

	Init(int(zerolog.ErrorLevel))
	require.Equal(t, zerolog.ErrorLevel, Get().GetLevel())
}
