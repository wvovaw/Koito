package sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestSearchArtists(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	mbid := uuid.New()
	image := uuid.New()
	alpha, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "Alpha", MusicBrainzID: mbid, Image: image, ImageSrc: "https://example.test/a.jpg",
		Aliases: []string{"Zeta Alias"},
	})
	require.NoError(t, err)
	_, err = s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Beta"})
	require.NoError(t, err)

	got, err := s.SearchArtists(ctx, "Alpha")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, alpha.ID, got[0].ID)
	assert.Equal(t, "Alpha", got[0].Name)
	require.NotNil(t, got[0].MbzID)
	assert.Equal(t, mbid, *got[0].MbzID)
	assert.Contains(t, got[0].Image.Small, image.String())

	for _, query := range []string{"alp", "ALPHA", "zeta", "ZETA ALIAS"} {
		t.Run("query "+query, func(t *testing.T) {
			got, err := s.SearchArtists(ctx, query)
			require.NoError(t, err)
			require.NotEmpty(t, got)
			assert.Equal(t, alpha.ID, got[0].ID)
		})
	}

	t.Run("no match", func(t *testing.T) {
		got, err := s.SearchArtists(ctx, "no-such-artist")
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("caps results at eight", func(t *testing.T) {
		for i := range 10 {
			_, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: fmt.Sprintf("Band %02d", i)})
			require.NoError(t, err)
		}
		got, err := s.SearchArtists(ctx, "Band")
		require.NoError(t, err)
		assert.Len(t, got, 8)
	})
}

func TestSearchAlbums(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	mbid := uuid.New()
	image := uuid.New()
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Deluxe Album", ArtistIDs: []int32{artist.ID}, MusicBrainzID: mbid,
		Image: image, ImageSrc: "https://example.test/album.jpg", VariousArtists: true,
		Aliases: []string{"Special Edition"},
	})
	require.NoError(t, err)
	_, err = s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Other", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)

	got, err := s.SearchAlbums(ctx, "Deluxe")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, album.ID, got[0].ID)
	assert.Equal(t, "Deluxe Album", got[0].Title)
	require.NotNil(t, got[0].MbzID)
	assert.Equal(t, mbid, *got[0].MbzID)
	assert.Contains(t, got[0].Image.Small, image.String())
	assert.True(t, got[0].VariousArtists)
	require.Len(t, got[0].Artists, 1)
	assert.Equal(t, artist.ID, got[0].Artists[0].ID)

	for _, query := range []string{"deluxe", "DELUXE", "edition", "special edition"} {
		t.Run("query "+query, func(t *testing.T) {
			got, err := s.SearchAlbums(ctx, query)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, album.ID, got[0].ID)
		})
	}

	t.Run("no match", func(t *testing.T) {
		got, err := s.SearchAlbums(ctx, "no-such-album")
		require.NoError(t, err)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("caps results at eight", func(t *testing.T) {
		for i := range 10 {
			_, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
				Title: fmt.Sprintf("Record %02d", i), ArtistIDs: []int32{artist.ID},
			})
			require.NoError(t, err)
		}
		got, err := s.SearchAlbums(ctx, "Record")
		require.NoError(t, err)
		assert.Len(t, got, 8)
	})
}

func TestSearchTracks(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	mbid := uuid.New()
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Hidden Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
		RecordingMbzID: mbid, Duration: 123, Aliases: []string{"Rare Song"},
	})
	require.NoError(t, err)
	_, err = s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Normal", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)

	got, err := s.SearchTracks(ctx, "Hidden")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, track.ID, got[0].ID)
	assert.Equal(t, "Hidden Track", got[0].Title)
	require.NotNil(t, got[0].MbzID)
	assert.Equal(t, mbid, *got[0].MbzID)
	assert.Equal(t, album.ID, got[0].AlbumID)
	require.Len(t, got[0].Artists, 1)
	assert.Equal(t, artist.ID, got[0].Artists[0].ID)

	for _, query := range []string{"hidden", "HIDDEN", "rare", "rare song"} {
		t.Run("query "+query, func(t *testing.T) {
			got, err := s.SearchTracks(ctx, query)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, track.ID, got[0].ID)
		})
	}

	t.Run("no match", func(t *testing.T) {
		got, err := s.SearchTracks(ctx, "no-such-track")
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("caps results at eight", func(t *testing.T) {
		for i := range 10 {
			_, err := s.SaveTrack(ctx, db.SaveTrackOpts{
				Title: fmt.Sprintf("Song %02d", i), AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
			})
			require.NoError(t, err)
		}
		got, err := s.SearchTracks(ctx, "Song")
		require.NoError(t, err)
		assert.Len(t, got, 8)
	})
}
