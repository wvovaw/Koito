package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const latestMigrationVersion = 5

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
	requireSchemaVersion(t, store, latestMigrationVersion)
}

func TestMigrationsAppliedToInMemory(t *testing.T) {
	store, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	requireSchemaVersion(t, store, latestMigrationVersion)
}

func TestNewReopenIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	store, err := New(dir)
	require.NoError(t, err)
	store.Close(context.Background())

	store, err = New(dir)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	requireSchemaVersion(t, store, latestMigrationVersion)
}

func TestNewInvalidPath(t *testing.T) {
	dir := t.TempDir()
	notADir := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(notADir, []byte("x"), 0o644))

	store, err := New(notADir)
	require.Error(t, err)
	require.Nil(t, store)
	require.Contains(t, err.Error(), "sqlite.New:")
}

func TestNewMigrationError(t *testing.T) {
	dir := t.TempDir()
	raw, err := sql.Open("sqlite", filepath.Join(dir, "koito.db"))
	require.NoError(t, err)
	_, err = raw.Exec(`CREATE TABLE tracks_new (id INTEGER)`)
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	store, err := New(dir)
	require.Error(t, err)
	require.Nil(t, store)
	require.Contains(t, err.Error(), "sqlite.New: goose:")
}

func TestNewInMemoryParallel(t *testing.T) {
	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			store, err := NewInMemory()
			if err != nil {
				errCh <- fmt.Errorf("worker %d: NewInMemory: %w", id, err)
				return
			}
			defer store.Close(context.Background())

			var version int64
			if err := store.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&version); err != nil {
				errCh <- fmt.Errorf("worker %d: query version: %w", id, err)
				return
			}
			if version != latestMigrationVersion {
				errCh <- fmt.Errorf("worker %d: version = %d, want %d", id, version, latestMigrationVersion)
				return
			}
			if err := store.Exec(`INSERT INTO users (username, password) VALUES (?, 0x123)`, fmt.Sprintf("user-%d", id)); err != nil {
				errCh <- fmt.Errorf("worker %d: insert user: %w", id, err)
				return
			}
			count, err := store.Count(`SELECT COUNT(*) FROM users`)
			if err != nil {
				errCh <- fmt.Errorf("worker %d: count users: %w", id, err)
				return
			}
			if count != 1 {
				errCh <- fmt.Errorf("worker %d: users = %d, want 1", id, count)
			}
		}(i)
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
}

func requireSchemaVersion(t *testing.T, store *Sqlite, want int64) {
	t.Helper()
	var version int64
	err := store.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&version)
	require.NoError(t, err)
	require.Equal(t, want, version)

	for _, table := range []string{
		"artists", "releases", "tracks", "listens",
		"users", "api_keys", "sessions", "track_redirects",
	} {
		exists, err := store.RowExists(
			`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)`,
			table,
		)
		require.NoError(t, err)
		require.True(t, exists, "missing table %s", table)
	}
}
