package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewUsesConfigDir(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	_, err = os.Stat(filepath.Join(dir, "koito.db"))
	require.NoError(t, err)
	require.NoError(t, store.Exec(`INSERT INTO users (username, password) VALUES ('test', 0x123)`))
	count, err := store.Count(`SELECT COUNT(*) FROM users`)
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
