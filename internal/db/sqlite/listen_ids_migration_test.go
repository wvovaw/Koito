package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	migrations_sqlite "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// TestListenIDsMigration upgrades a database that still uses the old
// listens schema (PRIMARY KEY (track_id, listened_at), no id) and verifies that
// migration 003 rebuilds the table without losing or duplicating history, then
// checks the new id behaviour: valid ids, monotonic ids that are not reused
// after a delete, insertion of new listens, and deletion by id.
func TestListenIDsMigration(t *testing.T) {
	ctx := context.Background()
	// A named shared-cache in-memory database keeps one logical database for the
	// single pooled connection, which goose and the statement assertions share.
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_pragma=foreign_keys(ON)", uuid.New().String())
	sqldb, err := sql.Open("sqlite", dsn)
	require.NoError(t, err)
	sqldb.SetMaxOpenConns(1)
	t.Cleanup(func() { sqldb.Close() })

	goose.SetBaseFS(migrations_sqlite.Files)
	goose.SetDialect("sqlite3")

	// Stop at the schema version that still has the pre-id listens table.
	require.NoError(t, goose.UpTo(sqldb, ".", 2))

	seedListenIDsFixture(t, sqldb)
	before := listenRowsAsStrings(t, sqldb)

	// Migrate to the latest version (includes 003_listen_ids.sql).
	require.NoError(t, goose.Up(sqldb, "."))

	t.Run("history is preserved", func(t *testing.T) {
		after := listenRowsAsStrings(t, sqldb)
		require.Equal(t, len(before), len(after))
		require.Equal(t, before, after)

		var count int
		require.NoError(t, sqldb.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&count))
		require.Equal(t, len(before), count)
	})

	t.Run("ids are valid and unique", func(t *testing.T) {
		var count, distinct, minID, maxID int64
		require.NoError(t, sqldb.QueryRow(
			`SELECT COUNT(*), COUNT(DISTINCT id), MIN(id), MAX(id) FROM listens`,
		).Scan(&count, &distinct, &minID, &maxID))
		require.EqualValues(t, len(before), count)
		require.EqualValues(t, count, distinct)
		require.Greater(t, minID, int64(0))
		require.Equal(t, count, maxID, "ids should be dense when assigned by the migration")
	})

	t.Run("integrity checks pass", func(t *testing.T) {
		var integrity string
		require.NoError(t, sqldb.QueryRow(`PRAGMA integrity_check`).Scan(&integrity))
		require.Equal(t, "ok", integrity)

		rows, err := sqldb.Query(`PRAGMA foreign_key_check`)
		require.NoError(t, err)
		defer rows.Close()
		require.False(t, rows.Next(), "foreign_key_check reported violations")
		require.NoError(t, rows.Err())
	})

	s := &Sqlite{db: sqldb}

	t.Run("new listens get monotonically increasing ids", func(t *testing.T) {
		var maxBefore int64
		require.NoError(t, sqldb.QueryRow(`SELECT MAX(id) FROM listens`).Scan(&maxBefore))

		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: 1,
			Time:    time.Unix(300, 0),
			UserID:  1,
			Client:  "dopamine",
		}))

		var newID int64
		require.NoError(t, sqldb.QueryRow(
			`SELECT id FROM listens WHERE track_id = 1 AND listened_at = 300`,
		).Scan(&newID))
		require.Greater(t, newID, maxBefore)
	})

	t.Run("duplicate listens are still ignored", func(t *testing.T) {
		var countBefore, countAfter int
		require.NoError(t, sqldb.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&countBefore))
		// Same (track_id, listened_at) as the row inserted above; UNIQUE still wins.
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: 1,
			Time:    time.Unix(300, 0),
			UserID:  1,
			Client:  "dopamine",
		}))
		require.NoError(t, sqldb.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&countAfter))
		require.Equal(t, countBefore, countAfter)
	})

	t.Run("delete by id works and ids are not reused", func(t *testing.T) {
		var deletedID, deletedUserID int32
		require.NoError(t, sqldb.QueryRow(
			`SELECT id, user_id FROM listens ORDER BY id DESC LIMIT 1`,
		).Scan(&deletedID, &deletedUserID))

		require.NoError(t, s.DeleteListenByID(ctx, deletedUserID, deletedID))
		var exists bool
		require.NoError(t, sqldb.QueryRow(
			`SELECT EXISTS (SELECT 1 FROM listens WHERE id = ?)`, deletedID,
		).Scan(&exists))
		require.False(t, exists)

		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: 2,
			Time:    time.Unix(400, 0),
			UserID:  2,
		}))
		var newID int64
		require.NoError(t, sqldb.QueryRow(
			`SELECT id FROM listens WHERE track_id = 2 AND listened_at = 400`,
		).Scan(&newID))
		require.Greater(t, newID, int64(deletedID), "AUTOINCREMENT must not reuse a deleted id")
	})

	t.Run("GetListensPaginated returns ids", func(t *testing.T) {
		resp, err := s.GetListensPaginated(ctx, db.GetItemsOpts{
			Page:      1,
			Limit:     100,
			Timeframe: db.Timeframe{From: time.Unix(0, 0), To: time.Now()},
		})
		require.NoError(t, err)
		require.NotEmpty(t, resp.Items)

		seen := make(map[int32]bool, len(resp.Items))
		for _, item := range resp.Items {
			require.Greater(t, item.ID, int32(0))
			require.False(t, seen[item.ID], "listen id %d returned twice", item.ID)
			seen[item.ID] = true
		}
	})

	t.Run("down migration is lossless", func(t *testing.T) {
		// Snapshot the current history, then roll back; the down migration must
		// reproduce the exact same rows in the pre-id schema.
		before := listenRowsAsStrings(t, sqldb)

		require.NoError(t, goose.DownTo(sqldb, ".", 2))

		var count int
		require.NoError(t, sqldb.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&count))
		require.Equal(t, len(before), count)
		require.Equal(t, before, listenRowsAsStrings(t, sqldb))

		// The id column is gone again: the old schema accepts the old column set.
		_, err := sqldb.Exec(
			`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (?,?,?,?)`,
			2, 500, 1, "",
		)
		require.NoError(t, err)

		rows, err := sqldb.Query(`PRAGMA foreign_key_check`)
		require.NoError(t, err)
		defer rows.Close()
		require.False(t, rows.Next(), "foreign_key_check reported violations after down migration")
		require.NoError(t, rows.Err())
	})
}

// seedListenIDsFixture inserts the minimum rows required by the listens foreign
// keys plus a few listens with distinct (track_id, listened_at) keys.
func seedListenIDsFixture(t *testing.T, sqldb *sql.DB) {
	t.Helper()
	stmts := []string{
		`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123), (2, 'two', 0x123)`,
		`INSERT INTO artists (id) VALUES (1)`,
		`INSERT INTO releases (id) VALUES (1)`,
		`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 100), (2, 1, 200)`,
		// The tracks_with_title view used by GetListensPaginated joins primary aliases.
		`INSERT INTO track_aliases (track_id, alias, source, is_primary) VALUES
			(1, 'one', 'User', 1),
			(2, 'two', 'User', 1)`,
		`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES
			(1, 100, 1, 'navidrome'),
			(1, 200, 1, ''),
			(2, 100, 2, 'cli')`,
	}
	for _, stmt := range stmts {
		_, err := sqldb.Exec(stmt)
		require.NoError(t, err, "seed: %s", stmt)
	}
}

// listenRowsAsStrings renders the non-id columns of every listen in a stable
// order so tests can compare the full history before and after a migration.
func listenRowsAsStrings(t *testing.T, sqldb *sql.DB) []string {
	t.Helper()
	rows, err := sqldb.Query(`
		SELECT track_id, listened_at, user_id, client
		FROM listens
		ORDER BY track_id, listened_at, user_id, client`)
	require.NoError(t, err)
	defer rows.Close()

	var out []string
	for rows.Next() {
		var trackID, listenedAt, userID int64
		var client string
		require.NoError(t, rows.Scan(&trackID, &listenedAt, &userID, &client))
		out = append(out, fmt.Sprintf("%d|%d|%d|%s", trackID, listenedAt, userID, client))
	}
	require.NoError(t, rows.Err())
	return out
}
