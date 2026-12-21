package handlers_test

import (
	"fmt"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
)

func ensureTestConfigLoaded() {
	if err := cfg.Load(func(string) string { return "" }, "test"); err != nil {
		panic(fmt.Sprintf("load test config: %v", err))
	}
}

// useTestConfig ensures the process-wide config is loaded and gives the test
// its own temporary config directory, restoring the previous one afterwards.
func useTestConfig(t *testing.T) string {
	t.Helper()
	ensureTestConfigLoaded()
	dir := t.TempDir()
	prev := cfg.ConfigDir()
	cfg.SetConfigDir(dir)
	t.Cleanup(func() { cfg.SetConfigDir(prev) })
	return dir
}
