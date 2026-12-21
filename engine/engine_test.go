package engine_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
)

func TestMain(m *testing.M) {
	if err := cfg.Load(func(string) string { return "" }, "test"); err != nil {
		fmt.Fprintf(os.Stderr, "Could not load cfg: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
