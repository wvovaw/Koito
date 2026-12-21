package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func newConstraintTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func TestSchemaConstraints(t *testing.T) {
	t.Run("foreign keys are enabled", func(t *testing.T) {
		s := newConstraintTestDB(t)
		var enabled int
		require.NoError(t, s.QueryRow(`PRAGMA foreign_keys`).Scan(&enabled))
		assert.Equal(t, 1, enabled)
	})

	t.Run("user constraints and cascades", func(t *testing.T) {
		s := newConstraintTestDB(t)
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00'), (2, 'bob', x'00')`))

		err := s.Exec(`INSERT INTO users(username, role, password) VALUES ('carol', 'owner', x'00')`)
		require.ErrorContains(t, err, "CHECK constraint failed")
		err = s.Exec(`INSERT INTO users(username, password) VALUES ('alice', x'00')`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")

		require.NoError(t, s.Exec(`INSERT INTO api_keys(key, user_id, created_at) VALUES ('hash-one', 1, 100)`))
		require.NoError(t, s.Exec(`INSERT INTO sessions(id, user_id, created_at, expires_at) VALUES ('s1', 1, 100, 200)`))
		err = s.Exec(`INSERT INTO api_keys(key, user_id, created_at) VALUES ('hash-one', 2, 100)`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
		err = s.Exec(`INSERT INTO api_keys(key, user_id, created_at) VALUES ('hash-two', 999, 100)`)
		require.ErrorContains(t, err, "FOREIGN KEY constraint failed")
		err = s.Exec(`INSERT INTO sessions(id, user_id, created_at, expires_at) VALUES ('s2', 999, 100, 200)`)
		require.ErrorContains(t, err, "FOREIGN KEY constraint failed")

		require.NoError(t, s.Exec(`DELETE FROM users WHERE id = 1`))
		for _, table := range []string{"api_keys", "sessions"} {
			count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
			require.NoError(t, err)
			assert.Zero(t, count, table)
		}
		var users int
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users))
		assert.Equal(t, 1, users)
	})

	t.Run("track and listen constraints and cascades", func(t *testing.T) {
		s := newConstraintTestDB(t)
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00')`))
		require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (1)`))
		require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (1)`))
		require.NoError(t, s.Exec(`INSERT INTO tracks(id, release_id) VALUES (1, 1)`))
		require.NoError(t, s.Exec(`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (1, 'Track', 'Canonical', 1)`))
		require.NoError(t, s.Exec(`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1)`))
		require.NoError(t, s.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (1, 100, 1)`))

		err := s.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (1, 100, 1)`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")
		err = s.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (999, 100, 1)`)
		require.ErrorContains(t, err, "FOREIGN KEY constraint failed")
		err = s.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (1, 101, 999)`)
		require.ErrorContains(t, err, "FOREIGN KEY constraint failed")
		err = s.Exec(`INSERT INTO tracks(id, release_id) VALUES (2, 999)`)
		require.ErrorContains(t, err, "FOREIGN KEY constraint failed")
		err = s.Exec(`INSERT INTO track_aliases(track_id, alias, source) VALUES (1, 'Track', 'Manual')`)
		require.ErrorContains(t, err, "UNIQUE constraint failed")

		require.NoError(t, s.Exec(`DELETE FROM listens WHERE listened_at = 100`))
		require.NoError(t, s.Exec(`INSERT INTO listens(track_id, listened_at, user_id) VALUES (1, 101, 1)`))
		require.NoError(t, s.Exec(`DELETE FROM tracks WHERE id = 1`))
		for _, table := range []string{"tracks", "track_aliases", "artist_tracks", "listens"} {
			count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
			require.NoError(t, err)
			assert.Zero(t, count, table)
		}
	})

	t.Run("deleting an artist cascades to orphaned release", func(t *testing.T) {
		s := newConstraintTestDB(t)
		ctx := context.Background()
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00')`))

		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Solo Artist", Aliases: []string{"Solo Alias"}})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "Solo Album", ArtistIDs: []int32{artist.ID}, Aliases: []string{"Solo Album Alias"},
		})
		require.NoError(t, err)
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Solo Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Aliases: []string{"Solo Track Alias"},
		})
		require.NoError(t, err)
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1,
		}))

		require.NoError(t, s.DeleteArtist(ctx, artist.ID))
		for _, table := range []string{
			"artists", "artist_aliases", "releases", "release_aliases",
			"tracks", "track_aliases", "artist_tracks", "artist_releases", "listens",
		} {
			count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
			require.NoError(t, err)
			assert.Zero(t, count, table)
		}
	})

	t.Run("deleting an album cascades to tracks listens aliases and redirects", func(t *testing.T) {
		s := newConstraintTestDB(t)
		ctx := context.Background()
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00')`))

		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "Album", ArtistIDs: []int32{artist.ID}, Aliases: []string{"Album Alias"},
		})
		require.NoError(t, err)
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1,
		}))
		insertTrackRedirect(t, s, "Artist", "Track", "", track.ID, true)

		require.NoError(t, s.DeleteAlbum(ctx, album.ID))
		for _, table := range []string{
			"releases", "release_aliases", "tracks", "track_aliases",
			"artist_tracks", "artist_releases", "listens", "track_redirects",
		} {
			count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
			require.NoError(t, err)
			assert.Zero(t, count, table)
		}
		var artists int
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&artists))
		assert.Equal(t, 1, artists, "artist rows are not implicitly deleted with an album")
		require.NoError(t, s.DeleteArtist(ctx, artist.ID))
	})

	t.Run("alias tables enforce primary keys", func(t *testing.T) {
		s := newConstraintTestDB(t)
		require.NoError(t, s.Exec(`
			INSERT INTO artists(id) VALUES (1);
			INSERT INTO releases(id) VALUES (1);
			INSERT INTO tracks(id, release_id) VALUES (1, 1);
			INSERT INTO artist_aliases(artist_id, alias, source) VALUES (1, 'a', 'Manual');
			INSERT INTO release_aliases(release_id, alias, source) VALUES (1, 'r', 'Manual');
			INSERT INTO track_aliases(track_id, alias, source) VALUES (1, 't', 'Manual');
		`))
		for _, stmt := range []string{
			`INSERT INTO artist_aliases(artist_id, alias, source) VALUES (1, 'a', 'Other')`,
			`INSERT INTO release_aliases(release_id, alias, source) VALUES (1, 'r', 'Other')`,
			`INSERT INTO track_aliases(track_id, alias, source) VALUES (1, 't', 'Other')`,
		} {
			require.ErrorContains(t, s.Exec(stmt), "UNIQUE constraint failed")
		}
	})
}
