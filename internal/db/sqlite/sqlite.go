package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	migrations_sqlite "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"

	"github.com/pressly/goose/v3"
)

const (
	defaultItemsPerPage = 20
	// maxOpenConns bounds SQLite connections while still allowing WAL readers
	// to run concurrently with the single writer (see docs/decisions.md).
	maxOpenConns = 8
)

type Sqlite struct {
	db           *sql.DB
	savepointSeq atomic.Uint64
}

func sqliteFileDSN(dbPath string, foreignKeys bool) string {
	fk := "OFF"
	if foreignKeys {
		fk = "ON"
	}
	// WAL allows concurrent readers with one writer. _txlock=immediate makes
	// write transactions take the write lock at BEGIN so busy_timeout waits
	// instead of failing a deferred read->write upgrade with SQLITE_BUSY_SNAPSHOT.
	return dbPath + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(" + fk + ")&_pragma=busy_timeout(5000)&_txlock=immediate"
}

func sqliteMemoryDSN(name string, foreignKeys bool) string {
	fk := "OFF"
	if foreignKeys {
		fk = "ON"
	}
	return fmt.Sprintf("file:%s?mode=memory&cache=shared&_pragma=foreign_keys(%s)", name, fk)
}

// migrateDBWithForeignKeysOff runs schema migrations on a connection with
// foreign-key enforcement disabled. 002_unique_mbid.sql rebuilds parent tables
// and relies on PRAGMA foreign_keys = OFF, which is a no-op inside goose's
// transaction, so with foreign keys enabled DROP TABLE cascades deletes.
func migrateDBWithForeignKeysOff(dsn string) error {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open migration connection: %w", err)
	}
	db.SetMaxOpenConns(1)
	defer func() { _ = db.Close() }()
	return migrateDB(db)
}

func New(configDir string) (*Sqlite, error) {
	dbPath := path.Join(configDir, "koito.db")
	db, err := sql.Open("sqlite", sqliteFileDSN(dbPath, true))
	if err != nil {
		return nil, fmt.Errorf("sqlite.New: open: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite.New: ping: %w", err)
	}

	if err := migrateDBWithForeignKeysOff(sqliteFileDSN(dbPath, false)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite.New: goose: %w", err)
	}

	return &Sqlite{db: db}, nil
}

// NewInMemory opens an isolated in-memory SQLite database and runs migrations.
// Each call produces an independent database, making it safe for parallel tests.
// Not intended for production use.
func NewInMemory() (*Sqlite, error) {
	// Named in-memory URIs with cache=shared let multiple sql.DB connections
	// share the same logical database within a process. A unique name per call
	// prevents parallel test instances from seeing each other's data.
	// SetMaxOpenConns(1) ensures goose and all subsequent queries use the same
	// underlying connection (required for in-memory databases to persist).
	name := uuid.New().String()
	sqldb, err := sql.Open("sqlite", sqliteMemoryDSN(name, true))
	if err != nil {
		return nil, fmt.Errorf("sqlite.NewInMemory: open: %w", err)
	}
	sqldb.SetMaxOpenConns(1)

	if err := sqldb.Ping(); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("sqlite.NewInMemory: ping: %w", err)
	}

	if err := migrateDBWithForeignKeysOff(sqliteMemoryDSN(name, false)); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("sqlite.NewInMemory: goose: %w", err)
	}

	return &Sqlite{db: sqldb}, nil
}

// migrateDB applies embedded migrations through an isolated goose provider, so
// concurrent databases never share goose package-level state. The provider is
// not closed because Provider.Close closes the underlying *sql.DB.
func migrateDB(db *sql.DB) error {
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		db,
		migrations_sqlite.Files,
		goose.WithDisableGlobalRegistry(true),
	)
	if err != nil {
		return fmt.Errorf("new provider: %w", err)
	}
	if _, err := provider.Up(context.Background()); err != nil {
		return err
	}
	if err := hashLegacyAPIKeys(context.Background(), db); err != nil {
		return err
	}
	return nil
}

// Not part of the DB interface this package implements. Only used for testing.
func (s *Sqlite) Exec(query string, args ...any) error {
	_, err := s.db.ExecContext(context.Background(), query, args...)
	return err
}

// Not part of the DB interface this package implements. Only used for testing.
func (s *Sqlite) RowExists(query string, args ...any) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(context.Background(), query, args...).Scan(&exists)
	return exists, err
}

func (s *Sqlite) Count(query string, args ...any) (count int, err error) {
	err = s.db.QueryRowContext(context.Background(), query, args...).Scan(&count)
	return
}

// Exposes a context-free QueryRow helper. Only used for testing. Not part of the DB interface this package implements.
func (s *Sqlite) QueryRow(query string, args ...any) *sql.Row {
	return s.db.QueryRowContext(context.Background(), query, args...)
}

// closeRows closes rows and records the close error unless another error is
// already being returned. Use with named returns: defer closeRows(&err, rows, op).
func closeRows(errp *error, rows *sql.Rows, op string) {
	if cerr := rows.Close(); cerr != nil && *errp == nil {
		*errp = fmt.Errorf("%s: close rows: %w", op, cerr)
	}
}

// requireRowAffected converts zero affected rows into db.ErrNotFound.
func requireRowAffected(res sql.Result, op string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: rows affected: %w", op, err)
	}
	if n == 0 {
		return fmt.Errorf("%s: %w", op, db.ErrNotFound)
	}
	return nil
}

// wrapWriteError maps SQLite unique constraint failures to db.ErrConflict.
func wrapWriteError(err error, op string) error {
	if isUniqueConstraintError(err) {
		return fmt.Errorf("%s: %w: %w", op, db.ErrConflict, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// requireRow checks that a row with the given id exists in table. Table names
// are compile-time constants supplied by this package, never user input.
func requireRow(ctx context.Context, q ports.Querier, table string, id int32, op string) error {
	var exists int
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id = ?)`, id).Scan(&exists)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if exists == 0 {
		return fmt.Errorf("%s: %w", op, db.ErrNotFound)
	}
	return nil
}

func (s *Sqlite) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Sqlite) Close(_ context.Context) {
	_ = s.db.Close()
}

// placeholders returns n comma-separated "?" placeholders for IN clauses.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func int32Args(ids []int32) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

func uniqueInt32(ids []int32) []int32 {
	seen := make(map[int32]struct{}, len(ids))
	out := make([]int32, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// artistsForTrack fetches artists for a track as []models.SimpleArtist,
// replacing the PG get_artists_for_track() function.
func (s *Sqlite) artistsForTrack(ctx context.Context, trackID int32) (artists []models.SimpleArtist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, awn.name, at2.is_primary
		FROM artist_tracks at2
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		JOIN artists a ON a.id = at2.artist_id
		WHERE at2.track_id = ?
		ORDER BY at2.is_primary DESC, awn.name`,
		trackID,
	)
	if err != nil {
		return nil, fmt.Errorf("artistsForTrack: %w", err)
	}
	defer closeRows(&err, rows, "artistsForTrack")
	for rows.Next() {
		var a models.SimpleArtist
		var isPrimary int
		if err := rows.Scan(&a.ID, &a.Name, &isPrimary); err != nil {
			return nil, fmt.Errorf("artistsForTrack: scan: %w", err)
		}
		artists = append(artists, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("artistsForTrack: rows: %w", err)
	}
	return artists, nil
}

// artistsForTracks fetches artists for multiple tracks in one query, keyed by
// track id and ordered like artistsForTrack.
func (s *Sqlite) artistsForTracks(ctx context.Context, trackIDs []int32) (artists map[int32][]models.SimpleArtist, err error) {
	if len(trackIDs) == 0 {
		return map[int32][]models.SimpleArtist{}, nil
	}
	ids := uniqueInt32(trackIDs)
	query := `
		SELECT at2.track_id, a.id, awn.name, at2.is_primary
		FROM artist_tracks at2
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		JOIN artists a ON a.id = at2.artist_id
		WHERE at2.track_id IN (` + placeholders(len(ids)) + `)
		ORDER BY at2.track_id, at2.is_primary DESC, awn.name`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(ids)...)
	if err != nil {
		return nil, fmt.Errorf("artistsForTracks: %w", err)
	}
	defer closeRows(&err, rows, "artistsForTracks")
	artists = make(map[int32][]models.SimpleArtist)
	for rows.Next() {
		var trackID int32
		var a models.SimpleArtist
		var isPrimary int
		if err := rows.Scan(&trackID, &a.ID, &a.Name, &isPrimary); err != nil {
			return nil, fmt.Errorf("artistsForTracks: scan: %w", err)
		}
		artists[trackID] = append(artists[trackID], a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("artistsForTracks: rows: %w", err)
	}
	return artists, nil
}

// artistsForRelease fetches artists for a release as []models.SimpleArtist,
// replacing the PG get_artists_for_release() function.
func (s *Sqlite) artistsForRelease(ctx context.Context, releaseID int32) (artists []models.SimpleArtist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, awn.name, ar.is_primary
		FROM artist_releases ar
		JOIN artists_with_name awn ON awn.id = ar.artist_id
		JOIN artists a ON a.id = ar.artist_id
		WHERE ar.release_id = ?
		ORDER BY ar.is_primary DESC, awn.name`,
		releaseID,
	)
	if err != nil {
		return nil, fmt.Errorf("artistsForRelease: %w", err)
	}
	defer closeRows(&err, rows, "artistsForRelease")
	for rows.Next() {
		var a models.SimpleArtist
		var isPrimary int
		if err := rows.Scan(&a.ID, &a.Name, &isPrimary); err != nil {
			return nil, fmt.Errorf("artistsForRelease: scan: %w", err)
		}
		artists = append(artists, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("artistsForRelease: rows: %w", err)
	}
	return artists, nil
}

// artistsForReleases fetches artists for multiple releases in one query,
// keyed by release id and ordered like artistsForRelease.
func (s *Sqlite) artistsForReleases(ctx context.Context, releaseIDs []int32) (artists map[int32][]models.SimpleArtist, err error) {
	if len(releaseIDs) == 0 {
		return map[int32][]models.SimpleArtist{}, nil
	}
	ids := uniqueInt32(releaseIDs)
	query := `
		SELECT ar.release_id, a.id, awn.name, ar.is_primary
		FROM artist_releases ar
		JOIN artists_with_name awn ON awn.id = ar.artist_id
		JOIN artists a ON a.id = ar.artist_id
		WHERE ar.release_id IN (` + placeholders(len(ids)) + `)
		ORDER BY ar.release_id, ar.is_primary DESC, awn.name`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(ids)...)
	if err != nil {
		return nil, fmt.Errorf("artistsForReleases: %w", err)
	}
	defer closeRows(&err, rows, "artistsForReleases")
	artists = make(map[int32][]models.SimpleArtist)
	for rows.Next() {
		var releaseID int32
		var a models.SimpleArtist
		var isPrimary int
		if err := rows.Scan(&releaseID, &a.ID, &a.Name, &isPrimary); err != nil {
			return nil, fmt.Errorf("artistsForReleases: scan: %w", err)
		}
		artists[releaseID] = append(artists[releaseID], a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("artistsForReleases: rows: %w", err)
	}
	return artists, nil
}

// aliasesForEntities fetches aliases for multiple entities in one query from
// the given alias table. table and idCol are compile-time constants supplied by
// this package, never user input.
func (s *Sqlite) aliasesForEntities(ctx context.Context, table, idCol string, ids []int32) (aliases map[int32][]models.Alias, err error) {
	if len(ids) == 0 {
		return map[int32][]models.Alias{}, nil
	}
	ids = uniqueInt32(ids)
	query := `SELECT ` + idCol + `, alias, source, is_primary FROM ` + table +
		` WHERE ` + idCol + ` IN (` + placeholders(len(ids)) + `) ORDER BY ` + idCol + `, rowid`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(ids)...)
	if err != nil {
		return nil, fmt.Errorf("aliasesForEntities: %w", err)
	}
	defer closeRows(&err, rows, "aliasesForEntities")
	aliases = make(map[int32][]models.Alias)
	for rows.Next() {
		var id int32
		var a models.Alias
		var isPrimary int
		if err := rows.Scan(&id, &a.Alias, &a.Source, &isPrimary); err != nil {
			return nil, fmt.Errorf("aliasesForEntities: scan: %w", err)
		}
		a.ID = id
		a.Primary = isPrimary == 1
		aliases[id] = append(aliases[id], a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("aliasesForEntities: rows: %w", err)
	}
	return aliases, nil
}

// artistsWithAliasesForTracks fetches fully-detailed artists (with aliases) for
// multiple tracks in two queries. Used for export.
func (s *Sqlite) artistsWithAliasesForTracks(ctx context.Context, trackIDs []int32) (artists map[int32][]models.ArtistWithFullAliases, err error) {
	if len(trackIDs) == 0 {
		return map[int32][]models.ArtistWithFullAliases{}, nil
	}
	ids := uniqueInt32(trackIDs)
	query := `
		SELECT at2.track_id, a.id, awn.name, a.musicbrainz_id, a.image, a.image_source
		FROM artist_tracks at2
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		JOIN artists a ON a.id = at2.artist_id
		WHERE at2.track_id IN (` + placeholders(len(ids)) + `)
		ORDER BY at2.track_id, at2.is_primary DESC, awn.name`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(ids)...)
	if err != nil {
		return nil, fmt.Errorf("artistsWithAliasesForTracks: %w", err)
	}
	defer closeRows(&err, rows, "artistsWithAliasesForTracks")

	artists = make(map[int32][]models.ArtistWithFullAliases)
	var artistIDs []int32
	for rows.Next() {
		var trackID int32
		var a models.ArtistWithFullAliases
		var mbzID, image, imageSrc sql.NullString
		if err := rows.Scan(&trackID, &a.ID, &a.Name, &mbzID, &image, &imageSrc); err != nil {
			return nil, fmt.Errorf("artistsWithAliasesForTracks: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = parseNullableUUID(image)
		artists[trackID] = append(artists[trackID], a)
		artistIDs = append(artistIDs, a.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("artistsWithAliasesForTracks: rows: %w", err)
	}
	// Close before the alias query so a single-connection pool cannot deadlock.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("artistsWithAliasesForTracks: close rows: %w", err)
	}

	aliases, err := s.aliasesForEntities(ctx, "artist_aliases", "artist_id", artistIDs)
	if err != nil {
		return nil, fmt.Errorf("artistsWithAliasesForTracks: aliases: %w", err)
	}
	for trackID, list := range artists {
		for i := range list {
			list[i].Aliases = aliases[list[i].ID]
		}
		artists[trackID] = list
	}
	return artists, nil
}

// tzOffset returns the UTC offset in seconds for a time.Location.
// Used to convert UTC Unix timestamps to local calendar dates in SQL.
// nullableUUID converts a *uuid.UUID to a sql.NullString for storage.
func nullableUUID(u *uuid.UUID) sql.NullString {
	if u == nil || *u == uuid.Nil {
		return sql.NullString{}
	}
	return sql.NullString{String: u.String(), Valid: true}
}

// parseNullableUUID converts a sql.NullString from storage back to *uuid.UUID.
func parseNullableUUID(s sql.NullString) *uuid.UUID {
	if !s.Valid || s.String == "" {
		return nil
	}
	u, err := uuid.Parse(s.String)
	if err != nil {
		return nil
	}
	return &u
}

// cleanOrphanedEntries removes tracks with no listens, cleans artist_release
// associations where the artist has no tracks in the release, and removes
// artists with no tracks. Mirrors PG CleanOrphanedEntries + the orphan trigger.
func cleanOrphanedEntries(ctx context.Context, tx querier) error {
	// delete tracks with no listens (e.g. the "from" track after a merge)
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM tracks WHERE id NOT IN (SELECT DISTINCT track_id FROM listens)`); err != nil {
		return err
	}
	// delete artist_releases where the artist has no tracks in that release;
	// the trigger trg_delete_orphan_releases then removes fully-empty releases
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM artist_releases
		WHERE NOT EXISTS (
			SELECT 1 FROM artist_tracks at2
			JOIN tracks t ON at2.track_id = t.id
			WHERE at2.artist_id = artist_releases.artist_id
			  AND t.release_id = artist_releases.release_id
		)`); err != nil {
		return err
	}
	// delete artists with no remaining track associations
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM artists WHERE id NOT IN (SELECT DISTINCT artist_id FROM artist_tracks)`); err != nil {
		return err
	}
	return nil
}

func (s *Sqlite) PurgeAllData(ctx context.Context) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("PurgeAllData: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Order respects foreign-key dependencies; cascades clean up junction and
	// alias tables automatically.
	for _, stmt := range []string{
		`DELETE FROM listens`,
		`DELETE FROM tracks`,
		`DELETE FROM releases`,
		`DELETE FROM artists`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("PurgeAllData: %w", err)
		}
	}
	return tx.Commit()
}

// compile-time assertion that *Sqlite implements db.DB
var _ db.DB = (*Sqlite)(nil)
