package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	migrations_sqlite "github.com/gabehf/koito/db/migrations_sqlite"
)

func openMigrationTestDB(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "koito.db")
	sqldb, err := sql.Open("sqlite", sqliteFileDSN(path, false))
	require.NoError(t, err)
	sqldb.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqldb.Close() })

	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		sqldb,
		migrations_sqlite.Files,
		goose.WithDisableGlobalRegistry(true),
	)
	require.NoError(t, err)
	return sqldb, provider
}

func migrationVersion(t *testing.T, provider *goose.Provider) int64 {
	t.Helper()
	version, err := provider.GetDBVersion(context.Background())
	require.NoError(t, err)
	return version
}

func requireColumn(t *testing.T, db *sql.DB, table, column string, want bool) {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	found := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		require.NoError(t, rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk))
		if name == column {
			found = true
		}
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, want, found, "column %s.%s", table, column)
}

func requireObjectExists(t *testing.T, db *sql.DB, objectType, name string, want bool) {
	t.Helper()
	var exists bool
	err := db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = ? AND name = ?)`,
		objectType, name,
	).Scan(&exists)
	require.NoError(t, err)
	assert.Equal(t, want, exists, "%s %s", objectType, name)
}

func TestMigrationsStepwiseUpgradePreservesData(t *testing.T) {
	ctx := context.Background()
	db, provider := openMigrationTestDB(t)
	require.Equal(t, int64(0), migrationVersion(t, provider))

	t.Run("version 001 initial schema", func(t *testing.T) {
		_, err := provider.UpTo(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, int64(1), migrationVersion(t, provider))

		for _, table := range []string{
			"artists", "artist_aliases", "releases", "artist_releases",
			"release_aliases", "tracks", "artist_tracks", "track_aliases",
			"users", "api_keys", "sessions", "listens",
		} {
			requireObjectExists(t, db, "table", table, true)
		}
		for _, view := range []string{"artists_with_name", "releases_with_title", "tracks_with_title"} {
			requireObjectExists(t, db, "view", view, true)
		}
		requireObjectExists(t, db, "trigger", "trg_delete_orphan_releases", true)
		requireColumn(t, db, "listens", "id", false)
		requireColumn(t, db, "artists", "country", false)
		requireColumn(t, db, "artists", "country_source", false)
		requireColumn(t, db, "artists", "resolution_status", false)
		requireColumn(t, db, "artists", "resolution_reason", false)

		_, err = db.Exec(`
			INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00'), (2, 'bob', x'00');
			INSERT INTO artists(id, musicbrainz_id) VALUES
				(1, '11111111-1111-1111-1111-111111111111'),
				(2, NULL);
			INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES
				(1, 'Artist One', 'Canonical', 1),
				(1, 'Alias One', 'Manual', 0),
				(2, 'Artist Two', 'Canonical', 1);
			INSERT INTO releases(id, musicbrainz_id, various_artists) VALUES
				(1, '22222222-2222-2222-2222-222222222222', 0);
			INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES
				(1, 'Release One', 'Canonical', 1);
			INSERT INTO tracks(id, musicbrainz_id, release_id, duration) VALUES
				(1, '33333333-3333-3333-3333-333333333333', 1, 180),
				(2, NULL, 1, 90);
			INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES
				(1, 'Track One', 'Canonical', 1),
				(2, 'Track Two', 'Canonical', 1);
			INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1), (1, 2, 1);
			INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1);
			INSERT INTO listens(track_id, listened_at, user_id, client) VALUES
				(1, 200, 1, 'client-a'),
				(2, 100, 2, 'client-b');
		`)
		require.NoError(t, err)
	})

	t.Run("version 002 preserves data and enforces unique mbid", func(t *testing.T) {
		_, err := provider.UpTo(ctx, 2)
		require.NoError(t, err)
		require.Equal(t, int64(2), migrationVersion(t, provider))

		var artists, releases, tracks, aliases, listens int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM releases`).Scan(&releases))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&tracks))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM artist_aliases`).Scan(&aliases))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&listens))
		require.Equal(t, 2, artists)
		require.Equal(t, 1, releases)
		require.Equal(t, 2, tracks)
		require.Equal(t, 3, aliases)
		require.Equal(t, 2, listens)
		for _, view := range []string{"artists_with_name", "releases_with_title", "tracks_with_title"} {
			requireObjectExists(t, db, "view", view, true)
		}
		requireObjectExists(t, db, "trigger", "trg_delete_orphan_releases", true)

		_, err = db.Exec(`INSERT INTO artists(musicbrainz_id) VALUES ('11111111-1111-1111-1111-111111111111')`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
		_, err = db.Exec(`INSERT INTO releases(musicbrainz_id) VALUES ('22222222-2222-2222-2222-222222222222')`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
		_, err = db.Exec(`INSERT INTO tracks(musicbrainz_id, release_id) VALUES ('33333333-3333-3333-3333-333333333333', 1)`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
	})

	t.Run("version 003 adds listen ids in row order", func(t *testing.T) {
		_, err := provider.UpTo(ctx, 3)
		require.NoError(t, err)
		require.Equal(t, int64(3), migrationVersion(t, provider))

		requireColumn(t, db, "listens", "id", true)
		rows, err := db.Query(`SELECT id, track_id, listened_at, user_id, client FROM listens ORDER BY id`)
		require.NoError(t, err)
		defer func() { require.NoError(t, rows.Close()) }()
		var ids []int32
		var trackIDs []int32
		for rows.Next() {
			var id, trackID, listenedAt, userID int32
			var client string
			require.NoError(t, rows.Scan(&id, &trackID, &listenedAt, &userID, &client))
			ids = append(ids, id)
			trackIDs = append(trackIDs, trackID)
		}
		require.NoError(t, rows.Err())
		assert.Equal(t, []int32{1, 2}, ids)
		assert.Equal(t, []int32{1, 2}, trackIDs, "existing listens must be copied in rowid order")

		_, err = db.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 300, 1, 'new')`)
		require.NoError(t, err)
		var newID int32
		require.NoError(t, db.QueryRow(`SELECT id FROM listens WHERE listened_at = 300`).Scan(&newID))
		assert.Equal(t, int32(3), newID)

		_, err = db.Exec(`DELETE FROM listens WHERE id = 3`)
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 400, 1, 'later')`)
		require.NoError(t, err)
		require.NoError(t, db.QueryRow(`SELECT id FROM listens WHERE listened_at = 400`).Scan(&newID))
		assert.Equal(t, int32(4), newID, "AUTOINCREMENT must not reuse deleted ids")

		_, err = db.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 200, 1, 'dup')`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
	})

	t.Run("version 004 creates track redirects", func(t *testing.T) {
		_, err := provider.UpTo(ctx, 4)
		require.NoError(t, err)
		require.Equal(t, int64(4), migrationVersion(t, provider))
		requireObjectExists(t, db, "table", "track_redirects", true)

		_, err = db.Exec(`
			INSERT INTO track_redirects (
				source_artist, source_title, source_album,
				display_artist, display_title, display_album,
				target_track_id, origin, enabled, created_at
			) VALUES ('artist', 'title', '', 'Artist', 'Title', '', 1, 'manual', 1, 100)`)
		require.NoError(t, err)
		_, err = db.Exec(`
			INSERT INTO track_redirects (
				source_artist, source_title, source_album,
				display_artist, display_title, display_album,
				target_track_id, origin, enabled, created_at
			) VALUES ('artist', 'title', '', 'Artist', 'Title', '', 2, 'manual', 1, 100)`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
	})

	t.Run("version 005 adds country columns and up is idempotent", func(t *testing.T) {
		_, err := provider.UpTo(ctx, 5)
		require.NoError(t, err)
		require.Equal(t, int64(5), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "country", true)
		requireColumn(t, db, "artists", "country_source", true)

		_, err = db.Exec(`UPDATE artists SET country = 'US', country_source = 'MusicBrainz' WHERE id = 1`)
		require.NoError(t, err)
		var country string
		require.NoError(t, db.QueryRow(`SELECT country FROM artists WHERE id = 1`).Scan(&country))
		assert.Equal(t, "US", country)

		results, err := provider.UpTo(ctx, 5)
		require.NoError(t, err)
		assert.Empty(t, results)
		require.Equal(t, int64(5), migrationVersion(t, provider))
		pending, err := provider.HasPending(ctx)
		require.NoError(t, err)
		assert.True(t, pending)

		var listens int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&listens))
		assert.Equal(t, 3, listens)
	})

	t.Run("version 006 adds resolution state and normalizes existing artists", func(t *testing.T) {
		_, err := db.Exec(`
			INSERT INTO artists(id, country, country_source) VALUES
				(3, NULL, 'Search'),
				(4, 'GB', 'Search'),
				(5, '', 'Search')`)
		require.NoError(t, err)

		results, err := provider.UpTo(ctx, 6)
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, int64(6), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "resolution_status", true)
		requireColumn(t, db, "artists", "resolution_reason", true)

		type artistResolution struct {
			country sql.NullString
			source  sql.NullString
			status  string
			reason  sql.NullString
		}
		expected := map[int32]artistResolution{
			1: {country: sql.NullString{String: "US", Valid: true}, source: sql.NullString{String: "MusicBrainz", Valid: true}, status: "resolved"},
			2: {status: "pending"},
			3: {status: "pending"},
			4: {country: sql.NullString{String: "GB", Valid: true}, source: sql.NullString{String: "Search", Valid: true}, status: "pending"},
			5: {status: "pending"},
		}
		for id, want := range expected {
			var got artistResolution
			require.NoError(t, db.QueryRow(
				`SELECT country, country_source, resolution_status, resolution_reason FROM artists WHERE id = ?`, id,
			).Scan(&got.country, &got.source, &got.status, &got.reason))
			assert.Equal(t, want, got, "artist %d", id)
		}

		_, err = db.Exec(`UPDATE artists SET resolution_status = 'bogus' WHERE id = 1`)
		require.ErrorContains(t, err, "CHECK constraint failed")
		_, err = db.Exec(`UPDATE artists SET resolution_reason = 'bogus' WHERE id = 1`)
		require.ErrorContains(t, err, "CHECK constraint failed")

		results, err = provider.UpTo(ctx, 6)
		require.NoError(t, err)
		assert.Empty(t, results)
		require.Equal(t, int64(6), migrationVersion(t, provider))
	})

	t.Run("version 007 adds resolution candidates without altering artists", func(t *testing.T) {
		type artistRow struct {
			id            int32
			mbzID         sql.NullString
			country       sql.NullString
			countrySource sql.NullString
			status        string
			reason        sql.NullString
		}
		readArtists := func(t *testing.T) []artistRow {
			t.Helper()
			rows, err := db.Query(`
				SELECT id, musicbrainz_id, country, country_source, resolution_status, resolution_reason
				FROM artists ORDER BY id`)
			require.NoError(t, err)
			defer func() { require.NoError(t, rows.Close()) }()
			var out []artistRow
			for rows.Next() {
				var r artistRow
				require.NoError(t, rows.Scan(&r.id, &r.mbzID, &r.country, &r.countrySource, &r.status, &r.reason))
				out = append(out, r)
			}
			require.NoError(t, rows.Err())
			return out
		}
		before := readArtists(t)
		require.NotEmpty(t, before)

		results, err := provider.Up(ctx)
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, int64(7), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "resolution_candidates_fetched_at", true)
		requireObjectExists(t, db, "table", "artist_resolution_candidates", true)
		requireObjectExists(t, db, "index", "idx_artist_resolution_candidates_artist_position", true)
		assert.Equal(t, before, readArtists(t))

		var fetched sql.NullInt64
		require.NoError(t, db.QueryRow(`SELECT resolution_candidates_fetched_at FROM artists WHERE id = 1`).Scan(&fetched))
		assert.False(t, fetched.Valid)

		_, err = db.Exec(`
			INSERT INTO artist_resolution_candidates (artist_id, position, mbid, name, aliases_json, fetched_at)
			VALUES (1, 0, 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Candidate', '[]', 100)`)
		require.NoError(t, err)
		_, err = db.Exec(`
			INSERT INTO artist_resolution_candidates (artist_id, position, mbid, name, aliases_json, fetched_at)
			VALUES (1, 1, 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Duplicate', '[]', 100)`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")

		results, err = provider.Up(ctx)
		require.NoError(t, err)
		assert.Empty(t, results)
		require.Equal(t, int64(7), migrationVersion(t, provider))
	})
}

func TestMigrationsDownAndBackUpPreserveData(t *testing.T) {
	ctx := context.Background()
	db, provider := openMigrationTestDB(t)
	_, err := provider.Up(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(7), migrationVersion(t, provider))

	_, err = db.Exec(`
		INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00');
		INSERT INTO artists(id, musicbrainz_id, country, country_source, resolution_status, resolution_candidates_fetched_at) VALUES (1, '11111111-1111-1111-1111-111111111111', 'US', 'MusicBrainz', 'resolved', 100);
		INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Canonical', 1);
		INSERT INTO releases(id) VALUES (1);
		INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES (1, 'Release', 'Canonical', 1);
		INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 120);
		INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (1, 'Track', 'Canonical', 1);
		INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1);
		INSERT INTO listens(track_id, listened_at, user_id, client) VALUES
			(1, 100, 1, 'a'),
			(1, 200, 1, 'b');
		INSERT INTO track_redirects (
			source_artist, source_title, source_album,
			display_artist, display_title, display_album,
			target_track_id, origin, enabled, created_at
		) VALUES ('old', 'track', '', 'old', 'track', '', 1, 'manual', 1, 100);
		INSERT INTO artist_resolution_candidates (
			artist_id, position, mbid, name, disambiguation, country, area, type,
			gender, begin_date, end_date, ended, score, aliases_json, fetched_at
		) VALUES (
			1, 0, 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'Candidate', 'Russian band', 'RU',
			'Russia', 'Group', 'Male', '2006', '2010', 1, 100, '["Alias"]', 100
		);
	`)
	require.NoError(t, err)

	t.Run("down to 6 drops resolution candidates", func(t *testing.T) {
		_, err := provider.DownTo(ctx, 6)
		require.NoError(t, err)
		require.Equal(t, int64(6), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "resolution_candidates_fetched_at", false)
		requireObjectExists(t, db, "table", "artist_resolution_candidates", false)
		requireObjectExists(t, db, "index", "idx_artist_resolution_candidates_artist_position", false)
		requireColumn(t, db, "artists", "resolution_status", true)
		requireColumn(t, db, "artists", "resolution_reason", true)

		var country sql.NullString
		var status string
		require.NoError(t, db.QueryRow(`SELECT country, resolution_status FROM artists WHERE id = 1`).Scan(&country, &status))
		assert.Equal(t, "US", country.String)
		assert.Equal(t, "resolved", status)

		_, err = provider.Up(ctx)
		require.NoError(t, err)
		require.Equal(t, int64(7), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "resolution_candidates_fetched_at", true)
		requireObjectExists(t, db, "table", "artist_resolution_candidates", true)
		var fetched sql.NullInt64
		require.NoError(t, db.QueryRow(`SELECT resolution_candidates_fetched_at FROM artists WHERE id = 1`).Scan(&fetched))
		assert.False(t, fetched.Valid)
		var candidates int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM artist_resolution_candidates`).Scan(&candidates))
		assert.Zero(t, candidates)
	})

	t.Run("down to 5 drops resolution columns", func(t *testing.T) {
		_, err := provider.DownTo(ctx, 5)
		require.NoError(t, err)
		require.Equal(t, int64(5), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "resolution_status", false)
		requireColumn(t, db, "artists", "resolution_reason", false)
		requireColumn(t, db, "artists", "resolution_candidates_fetched_at", false)
		requireObjectExists(t, db, "table", "artist_resolution_candidates", false)
		requireColumn(t, db, "artists", "country", true)
		requireColumn(t, db, "artists", "country_source", true)

		var country sql.NullString
		require.NoError(t, db.QueryRow(`SELECT country FROM artists WHERE id = 1`).Scan(&country))
		assert.Equal(t, "US", country.String)

		_, err = provider.Up(ctx)
		require.NoError(t, err)
		require.Equal(t, int64(7), migrationVersion(t, provider))
		var status string
		require.NoError(t, db.QueryRow(`SELECT resolution_status FROM artists WHERE id = 1`).Scan(&status))
		assert.Equal(t, "resolved", status)
	})

	t.Run("down to 4 drops country columns", func(t *testing.T) {
		_, err := provider.DownTo(ctx, 4)
		require.NoError(t, err)
		require.Equal(t, int64(4), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "country", false)
		requireColumn(t, db, "artists", "country_source", false)
		requireColumn(t, db, "artists", "resolution_status", false)
		requireColumn(t, db, "artists", "resolution_reason", false)

		var artists, listens, redirects int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&listens))
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM track_redirects`).Scan(&redirects))
		assert.Equal(t, 1, artists)
		assert.Equal(t, 2, listens)
		assert.Equal(t, 1, redirects)

		_, err = provider.Up(ctx)
		require.NoError(t, err)
		require.Equal(t, int64(7), migrationVersion(t, provider))
		requireColumn(t, db, "artists", "country", true)
		var country sql.NullString
		require.NoError(t, db.QueryRow(`SELECT country FROM artists WHERE id = 1`).Scan(&country))
		assert.False(t, country.Valid, "re-adding country columns yields NULL")
		var status string
		require.NoError(t, db.QueryRow(`SELECT resolution_status FROM artists WHERE id = 1`).Scan(&status))
		assert.Equal(t, "pending", status)
	})

	t.Run("down to 3 drops track redirects", func(t *testing.T) {
		_, err := provider.DownTo(ctx, 3)
		require.NoError(t, err)
		require.Equal(t, int64(3), migrationVersion(t, provider))
		requireObjectExists(t, db, "table", "track_redirects", false)

		var listens int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&listens))
		assert.Equal(t, 2, listens)

		_, err = provider.Up(ctx)
		require.NoError(t, err)
		require.Equal(t, int64(7), migrationVersion(t, provider))
		var redirects int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM track_redirects`).Scan(&redirects))
		assert.Zero(t, redirects)
	})

	t.Run("down to 2 removes listen ids losslessly", func(t *testing.T) {
		_, err := provider.DownTo(ctx, 2)
		require.NoError(t, err)
		require.Equal(t, int64(2), migrationVersion(t, provider))
		requireColumn(t, db, "listens", "id", false)

		rows, err := db.Query(`SELECT track_id, listened_at, user_id, client FROM listens ORDER BY listened_at`)
		require.NoError(t, err)
		type listenRow struct {
			trackID, listenedAt, userID int32
			client                      string
		}
		var got []listenRow
		for rows.Next() {
			var r listenRow
			require.NoError(t, rows.Scan(&r.trackID, &r.listenedAt, &r.userID, &r.client))
			got = append(got, r)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		assert.Equal(t, []listenRow{
			{trackID: 1, listenedAt: 100, userID: 1, client: "a"},
			{trackID: 1, listenedAt: 200, userID: 1, client: "b"},
		}, got)

		_, err = provider.UpTo(ctx, 3)
		require.NoError(t, err)
		require.Equal(t, int64(3), migrationVersion(t, provider))
		var firstID, secondID int32
		require.NoError(t, db.QueryRow(`SELECT id FROM listens WHERE listened_at = 100`).Scan(&firstID))
		require.NoError(t, db.QueryRow(`SELECT id FROM listens WHERE listened_at = 200`).Scan(&secondID))
		assert.Equal(t, int32(1), firstID)
		assert.Equal(t, int32(2), secondID)
	})
}

func newLegacyVersion1Path(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "koito.db")
	db, err := sql.Open("sqlite", sqliteFileDSN(path, true))
	require.NoError(t, err)
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
		CREATE TABLE goose_db_version (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version_id INTEGER NOT NULL,
			is_applied INTEGER NOT NULL,
			tstamp TIMESTAMP DEFAULT (datetime('now'))
		);
		INSERT INTO goose_db_version(version_id, is_applied) VALUES (0, 1), (1, 1);
		CREATE TABLE users (
			id INTEGER PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
			password BLOB NOT NULL
		);
		CREATE TABLE artists (
			id INTEGER PRIMARY KEY,
			musicbrainz_id TEXT,
			image TEXT,
			image_source TEXT
		);
		CREATE TABLE artist_aliases (
			artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
			alias TEXT NOT NULL,
			source TEXT NOT NULL,
			is_primary INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (artist_id, alias)
		);
		CREATE TABLE releases (
			id INTEGER PRIMARY KEY,
			musicbrainz_id TEXT,
			image TEXT,
			image_source TEXT,
			various_artists INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE artist_releases (
			artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
			release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
			is_primary INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (artist_id, release_id)
		);
		CREATE TABLE release_aliases (
			release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
			alias TEXT NOT NULL,
			source TEXT NOT NULL,
			is_primary INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (release_id, alias)
		);
		CREATE TABLE tracks (
			id INTEGER PRIMARY KEY,
			musicbrainz_id TEXT,
			release_id INTEGER NOT NULL REFERENCES releases(id) ON DELETE CASCADE,
			duration INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE artist_tracks (
			artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
			track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
			is_primary INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (artist_id, track_id)
		);
		CREATE TABLE track_aliases (
			track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
			alias TEXT NOT NULL,
			source TEXT NOT NULL,
			is_primary INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (track_id, alias)
		);
		CREATE TABLE api_keys (
			id INTEGER PRIMARY KEY,
			key TEXT NOT NULL UNIQUE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			created_at INTEGER NOT NULL,
			label TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE sessions (
			id TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			persistent INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE listens (
			track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
			listened_at INTEGER NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			client TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (track_id, listened_at)
		);
	`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return path
}

func TestMigration002UpgradesLegacySchemaWithoutUnique(t *testing.T) {
	path := newLegacyVersion1Path(t)
	raw, err := sql.Open("sqlite", sqliteFileDSN(path, true))
	require.NoError(t, err)
	_, err = raw.Exec(`
		INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00');
		INSERT INTO artists(id, musicbrainz_id) VALUES
			(1, '11111111-1111-1111-1111-111111111111'),
			(2, NULL),
			(3, NULL);
		INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES
			(1, 'Artist One', 'Canonical', 1),
			(2, 'Artist Two', 'Canonical', 1);
		INSERT INTO releases(id, musicbrainz_id) VALUES (1, '22222222-2222-2222-2222-222222222222');
		INSERT INTO release_aliases(release_id, alias, source, is_primary)
			VALUES (1, 'Release One', 'Canonical', 1);
		INSERT INTO tracks(id, musicbrainz_id, release_id, duration) VALUES
			(1, '33333333-3333-3333-3333-333333333333', 1, 120),
			(2, NULL, 1, 60);
		INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES
			(1, 'Track One', 'Canonical', 1),
			(2, 'Track Two', 'Canonical', 1);
		INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1), (1, 2, 1);
		INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1);
		INSERT INTO listens(track_id, listened_at, user_id, client) VALUES
			(1, 100, 1, 'a'),
			(2, 200, 1, 'b');
	`)
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	store, err := New(filepath.Dir(path))
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	var version int64
	require.NoError(t, store.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&version))
	assert.Equal(t, int64(7), version)
	requireColumn(t, store.db, "artists", "resolution_candidates_fetched_at", true)
	requireObjectExists(t, store.db, "table", "artist_resolution_candidates", true)

	var pendingArtists int
	require.NoError(t, store.QueryRow(`SELECT COUNT(*) FROM artists WHERE resolution_status = 'pending'`).Scan(&pendingArtists))
	assert.Equal(t, 3, pendingArtists)

	for table, want := range map[string]int{
		"users":           1,
		"artists":         3,
		"artist_aliases":  2,
		"releases":        1,
		"release_aliases": 1,
		"tracks":          2,
		"track_aliases":   2,
		"artist_tracks":   2,
		"artist_releases": 1,
		"listens":         2,
	} {
		var count int
		require.NoError(t, store.QueryRow(`SELECT COUNT(*) FROM `+table).Scan(&count))
		assert.Equal(t, want, count, table)
	}
	for _, view := range []string{"artists_with_name", "releases_with_title", "tracks_with_title"} {
		var exists bool
		require.NoError(t, store.QueryRow(
			`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'view' AND name = ?)`, view,
		).Scan(&exists))
		assert.True(t, exists, "view %s", view)
	}
	var trigger bool
	require.NoError(t, store.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'trigger' AND name = 'trg_delete_orphan_releases')`,
	).Scan(&trigger))
	assert.True(t, trigger)

	var foreignKeys int
	require.NoError(t, store.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys))
	assert.Equal(t, 1, foreignKeys)
	err = store.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (999, 300, 1)`)
	require.ErrorContains(t, err, "FOREIGN KEY constraint failed")

	err = store.Exec(`INSERT INTO artists(musicbrainz_id) VALUES ('11111111-1111-1111-1111-111111111111')`)
	require.ErrorContains(t, err, "UNIQUE constraint failed")
	err = store.Exec(`INSERT INTO releases(musicbrainz_id) VALUES ('22222222-2222-2222-2222-222222222222')`)
	require.ErrorContains(t, err, "UNIQUE constraint failed")
	err = store.Exec(`INSERT INTO tracks(musicbrainz_id, release_id) VALUES ('33333333-3333-3333-3333-333333333333', 1)`)
	require.ErrorContains(t, err, "UNIQUE constraint failed")

	t.Run("duplicate legacy mbids fail and roll back", func(t *testing.T) {
		path := newLegacyVersion1Path(t)
		raw, err := sql.Open("sqlite", sqliteFileDSN(path, true))
		require.NoError(t, err)
		_, err = raw.Exec(`
			INSERT INTO artists(id, musicbrainz_id) VALUES
				(1, '11111111-1111-1111-1111-111111111111'),
				(2, '11111111-1111-1111-1111-111111111111');
		`)
		require.NoError(t, err)
		require.NoError(t, raw.Close())

		store, err := New(filepath.Dir(path))
		require.Error(t, err)
		require.Nil(t, store)
		require.ErrorContains(t, err, "UNIQUE constraint failed")

		raw, err = sql.Open("sqlite", sqliteFileDSN(path, true))
		require.NoError(t, err)
		var version int64
		require.NoError(t, raw.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&version))
		assert.Equal(t, int64(1), version)
		var count int
		require.NoError(t, raw.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&count))
		assert.Equal(t, 2, count)
		_, err = raw.Exec(`INSERT INTO artists(id, musicbrainz_id) VALUES
			(3, '11111111-1111-1111-1111-111111111111')`)
		require.NoError(t, err)
		require.NoError(t, raw.Close())
	})
}

func TestMigrationFailureRollsBack(t *testing.T) {
	ctx := context.Background()
	db, provider := openMigrationTestDB(t)
	_, err := provider.UpTo(ctx, 4)
	require.NoError(t, err)

	_, err = db.Exec(`
		INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00');
		INSERT INTO artists(id) VALUES (1);
		INSERT INTO artist_aliases(artist_id, alias, source, is_primary)
			VALUES (1, 'Artist', 'Canonical', 1);
		INSERT INTO releases(id) VALUES (1);
		INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 100);
		-- Make the second statement of migration 005 fail after the first succeeds.
		ALTER TABLE artists ADD COLUMN country_source TEXT;
	`)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 5)
	require.Error(t, err)
	require.Equal(t, int64(4), migrationVersion(t, provider))

	requireColumn(t, db, "artists", "country", false)
	requireColumn(t, db, "artists", "country_source", true)
	var artists, tracks int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists))
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM tracks`).Scan(&tracks))
	assert.Equal(t, 1, artists)
	assert.Equal(t, 1, tracks)
}
