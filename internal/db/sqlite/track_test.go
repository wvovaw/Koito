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

func TestSaveTrackWithAliases(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Album",
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)

	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:       "Track",
		AlbumID:     album.ID,
		ArtistIDs:   []int32{artist.ID},
		Duration:    123,
		Aliases:     []string{"Track Alias", " Track Alias Two ", "Track Alias", "Track"},
		AliasSource: "Import",
	})
	require.NoError(t, err)
	assert.Equal(t, "Track", track.Title)

	aliases, err := s.GetAllTrackAliases(ctx, track.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 3)
	byName := aliasMap(aliases)
	assert.Equal(t, "Canonical", byName["Track"].Source)
	assert.True(t, byName["Track"].Primary)
	assert.Equal(t, "Import", byName["Track Alias"].Source)
	assert.False(t, byName["Track Alias"].Primary)
	assert.Equal(t, "Import", byName["Track Alias Two"].Source)
	assert.False(t, byName["Track Alias Two"].Primary)

	defaultTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Default Track",
		AlbumID:   album.ID,
		ArtistIDs: []int32{artist.ID},
		Aliases:   []string{"Default Alias"},
	})
	require.NoError(t, err)
	aliases, err = s.GetAllTrackAliases(ctx, defaultTrack.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 2)
	assert.Equal(t, "MusicBrainz", aliasMap(aliases)["Default Alias"].Source)

	require.NoError(t, s.SaveTrackAliases(ctx, track.ID, []string{"Manual Track Alias", "Track Alias"}, "Manual"))
	aliases, err = s.GetAllTrackAliases(ctx, track.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 4)
	assert.Equal(t, "Manual", aliasMap(aliases)["Manual Track Alias"].Source)
}

func TestSaveTrackAliasFailureRollsBack(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artistOne, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist One"})
	require.NoError(t, err)
	artistTwo, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist Two"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Album",
		ArtistIDs: []int32{artistOne.ID},
	})
	require.NoError(t, err)

	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Broken",
		AlbumID:   album.ID,
		ArtistIDs: []int32{artistOne.ID, artistTwo.ID},
		Aliases:   []string{"Valid", "   "},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blank")
	assert.Nil(t, track)

	for _, query := range []string{
		`SELECT COUNT(*) FROM tracks`,
		`SELECT COUNT(*) FROM track_aliases`,
		`SELECT COUNT(*) FROM artist_tracks`,
	} {
		count, err := s.Count(query)
		require.NoError(t, err)
		assert.Zero(t, count, query)
	}

	var count int
	require.NoError(t, s.QueryRow(
		`SELECT COUNT(*) FROM artist_releases WHERE release_id = ? AND artist_id = ?`,
		album.ID, artistTwo.ID).Scan(&count))
	assert.Zero(t, count)
	require.NoError(t, s.QueryRow(
		`SELECT COUNT(*) FROM artist_releases WHERE release_id = ? AND artist_id = ?`,
		album.ID, artistOne.ID).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestDeleteTrackRollsBackOnFailure(t *testing.T) {
	s := newTrackTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, s.Exec(
		`CREATE TRIGGER fail_delete_artist BEFORE DELETE ON artists BEGIN SELECT RAISE(ABORT, 'delete boom'); END`))

	err := s.DeleteTrack(ctx, 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete boom")

	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM artists`:         2,
		`SELECT COUNT(*) FROM releases`:        1,
		`SELECT COUNT(*) FROM tracks`:          1,
		`SELECT COUNT(*) FROM artist_tracks`:   1,
		`SELECT COUNT(*) FROM artist_releases`: 1,
		`SELECT COUNT(*) FROM listens`:         1,
	} {
		count, err := s.Count(query)
		require.NoError(t, err)
		assert.Equal(t, want, count, query)
	}
}

func TestTrackErrorConsistency(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	mbid := uuid.New()
	first, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "First", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, RecordingMbzID: mbid})
	require.NoError(t, err)
	_, err = s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Duplicate", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, RecordingMbzID: mbid})
	require.ErrorIs(t, err, db.ErrConflict)

	second, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Second", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	otherMbid := uuid.New()
	require.NoError(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{ID: second.ID, MusicBrainzID: otherMbid}))
	require.ErrorIs(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{ID: first.ID, MusicBrainzID: otherMbid}), db.ErrConflict)
	require.ErrorIs(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{ID: 999, MusicBrainzID: uuid.New(), Duration: 10}), db.ErrNotFound)

	require.ErrorIs(t, s.DeleteTrack(ctx, 999), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteTrackAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SetPrimaryTrackAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SaveTrackAliases(ctx, 999, []string{"alias"}, "Manual"), db.ErrNotFound)
	require.ErrorIs(t, func() error {
		_, err := s.MergeTracks(ctx, 999, first.ID, false)
		return err
	}(), db.ErrNotFound)
	require.ErrorIs(t, func() error {
		_, err := s.MergeTracks(ctx, first.ID, 999, false)
		return err
	}(), db.ErrNotFound)
}
