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

func TestSaveAlbumWithAliases(t *testing.T) {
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
		Aliases:   []string{"Album Alias", " Album Alias Two ", "Album Alias", "Album"},
	})
	require.NoError(t, err)
	assert.Equal(t, "Album", album.Title)

	aliases, err := s.GetAllAlbumAliases(ctx, album.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 3)
	byName := aliasMap(aliases)
	assert.Equal(t, "Canonical", byName["Album"].Source)
	assert.True(t, byName["Album"].Primary)
	assert.Equal(t, "MusicBrainz", byName["Album Alias"].Source)
	assert.False(t, byName["Album Alias"].Primary)
	assert.Equal(t, "MusicBrainz", byName["Album Alias Two"].Source)
	assert.False(t, byName["Album Alias Two"].Primary)

	var isPrimary int
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_releases WHERE release_id = ? AND artist_id = ?`,
		album.ID, artist.ID).Scan(&isPrimary))
	assert.Equal(t, 1, isPrimary)

	require.NoError(t, s.SaveAlbumAliases(ctx, album.ID, []string{"Manual Album Alias", "Album Alias"}, "Manual"))
	aliases, err = s.GetAllAlbumAliases(ctx, album.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 4)
	assert.Equal(t, "Manual", aliasMap(aliases)["Manual Album Alias"].Source)
}

func TestSaveAlbumAliasFailureRollsBack(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Broken",
		ArtistIDs: []int32{artist.ID},
		Aliases:   []string{"Valid", "   "},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blank")
	assert.Nil(t, album)

	for _, query := range []string{
		`SELECT COUNT(*) FROM releases`,
		`SELECT COUNT(*) FROM release_aliases`,
		`SELECT COUNT(*) FROM artist_releases`,
	} {
		count, err := s.Count(query)
		require.NoError(t, err)
		assert.Zero(t, count, query)
	}
	count, err := s.Count(`SELECT COUNT(*) FROM artists`)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestMergeAlbumsNoDeadlockOnSingleConn(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Merge Artist"})
	require.NoError(t, err)
	from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "From", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "To", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Track",
		AlbumID:   from.ID,
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID,
		Time:    time.Unix(100, 0),
		UserID:  1,
	}))

	require.NoError(t, s.MergeAlbums(ctx, from.ID, to.ID, false))

	var releaseID int32
	require.NoError(t, s.QueryRow(`SELECT release_id FROM tracks WHERE id = ?`, track.ID).Scan(&releaseID))
	assert.Equal(t, to.ID, releaseID)
	exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = ?)`, from.ID)
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestMergeAlbumsRollsBackOnMidOperationFailure(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Merge Artist"})
	require.NoError(t, err)
	from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "From", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "To", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Track",
		AlbumID:   from.ID,
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	orphan, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Orphan",
		AlbumID:   from.ID,
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID,
		Time:    time.Unix(100, 0),
		UserID:  1,
	}))
	require.NoError(t, s.Exec(
		`CREATE TRIGGER fail_merge BEFORE DELETE ON releases BEGIN SELECT RAISE(ABORT, 'merge boom'); END`))

	err = s.MergeAlbums(ctx, from.ID, to.ID, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "merge boom")

	exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = ?)`, from.ID)
	require.NoError(t, err)
	assert.True(t, exists, "source album must still exist after rollback")
	for _, id := range []int32{track.ID, orphan.ID} {
		var releaseID int32
		require.NoError(t, s.QueryRow(`SELECT release_id FROM tracks WHERE id = ?`, id).Scan(&releaseID))
		assert.Equal(t, from.ID, releaseID, "track %d must stay on source album", id)
	}
}

func TestAlbumErrorConsistency(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	mbid := uuid.New()
	first, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "First", ArtistIDs: []int32{artist.ID}, MusicBrainzID: mbid})
	require.NoError(t, err)
	_, err = s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Duplicate", ArtistIDs: []int32{artist.ID}, MusicBrainzID: mbid})
	require.ErrorIs(t, err, db.ErrConflict)

	second, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Second", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	otherMbid := uuid.New()
	require.NoError(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: second.ID, MusicBrainzID: otherMbid}))
	require.ErrorIs(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: first.ID, MusicBrainzID: otherMbid}), db.ErrConflict)
	require.ErrorIs(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: 999, VariousArtistsUpdate: true}), db.ErrNotFound)

	require.ErrorIs(t, s.DeleteAlbum(ctx, 999), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteAlbumAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SetPrimaryAlbumAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SaveAlbumAliases(ctx, 999, []string{"alias"}, "Manual"), db.ErrNotFound)
	require.ErrorIs(t, s.MergeAlbums(ctx, 999, first.ID, false), db.ErrNotFound)
	require.ErrorIs(t, s.MergeAlbums(ctx, first.ID, 999, false), db.ErrNotFound)
}
