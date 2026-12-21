package handlers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/cfg"
)

// useTestConfig ensures the process-wide config is loaded and gives the test
// its own temporary config directory, restoring the previous one afterwards.
func useTestConfig(t *testing.T) string {
	t.Helper()
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	dir := t.TempDir()
	prev := cfg.ConfigDir()
	cfg.SetConfigDir(dir)
	t.Cleanup(func() { cfg.SetConfigDir(prev) })
	return dir
}
