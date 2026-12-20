package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func newTrackTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (1),(2)`))
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (1)`))
	require.NoError(t, s.Exec(`INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 100)`))
	require.NoError(t, s.Exec(`
		INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1)`))
	require.NoError(t, s.Exec(`
		INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1)`))
	// Keep the track alive across cleanOrphanedEntries.
	require.NoError(t, s.Exec(`
		INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 100, 1, '')`))
	return s
}

func TestUpdateTrackNoDeadlockOnSingleConn(t *testing.T) {
	s := newTrackTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	mbzID := uuid.New()
	err := s.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:            1,
		MusicBrainzID: mbzID,
		Duration:      240,
		AddArtists:    []int32{2},
	})
	require.NoError(t, err)

	var gotMbz string
	var gotDuration int32
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id, duration FROM tracks WHERE id = 1`).Scan(&gotMbz, &gotDuration))
	assert.Equal(t, mbzID.String(), gotMbz)
	assert.Equal(t, int32(240), gotDuration)

	var isPrimary int
	require.NoError(t, s.QueryRow(`
		SELECT is_primary FROM artist_tracks WHERE artist_id = 2 AND track_id = 1`).Scan(&isPrimary))
	assert.Equal(t, 0, isPrimary)
	require.NoError(t, s.QueryRow(`
		SELECT is_primary FROM artist_releases WHERE artist_id = 2 AND release_id = 1`).Scan(&isPrimary))
	assert.Equal(t, 0, isPrimary)

	// Removing a non-primary artist drops it (and its orphaned release association);
	// removing the primary artist leaves it in place.
	err = s.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:            1,
		RemoveArtists: []int32{1, 2},
	})
	require.NoError(t, err)

	var count int
	require.NoError(t, s.QueryRow(`
		SELECT COUNT(*) FROM artist_tracks WHERE track_id = 1`).Scan(&count))
	assert.Equal(t, 1, count)
	require.NoError(t, s.QueryRow(`
		SELECT COUNT(*) FROM artist_tracks WHERE artist_id = 1 AND track_id = 1 AND is_primary = 1`).Scan(&count))
	assert.Equal(t, 1, count)
	require.NoError(t, s.QueryRow(`
		SELECT COUNT(*) FROM artist_releases WHERE release_id = 1`).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestUpdateTrackMissingTrack(t *testing.T) {
	s := newTrackTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := s.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:         999,
		AddArtists: []int32{2},
	})
	require.ErrorIs(t, err, db.ErrNotFound)
}
