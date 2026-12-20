package sqlite

import (
	"context"
	"testing"
	"time"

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
