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

func TestFuzzyScoreCaseInsensitive(t *testing.T) {
	tests := []struct {
		name   string
		query  string
		target string
		want   float64
	}{
		{name: "cyrillic uppercase query", query: "ПОШЛАЯ", target: "Пошлая", want: 1},
		{name: "cyrillic lowercase query", query: "пошлая", target: "Пошлая", want: 1},
		{name: "cyrillic uppercase target", query: "пошлая", target: "ПОШЛАЯ", want: 1},
		{name: "latin uppercase query", query: "ALPHA", target: "Alpha", want: 1},
		{name: "latin lowercase query", query: "alpha", target: "Alpha", want: 1},
		{name: "latin uppercase target", query: "alpha", target: "ALPHA", want: 1},
		{name: "exact", query: "Alpha", target: "Alpha", want: 1},
		{name: "diacritics and case", query: "CAFE", target: "Café", want: 1},
		{name: "case folded expansion", query: "STRASSE", target: "Straße", want: 1},
		{name: "no match", query: "zeta", target: "Alpha", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, tt.want, fuzzyScore(tt.query, tt.target), 1e-9)
		})
	}

	require.Positive(t, fuzzyScore("пошл", "Пошлая"))
	assert.Equal(t, fuzzyScore("пошл", "Пошлая"), fuzzyScore("ПОШЛ", "Пошлая"))
	require.Positive(t, fuzzyScore("alp", "Alpha"))
	assert.Equal(t, fuzzyScore("alp", "Alpha"), fuzzyScore("ALP", "Alpha"))
	assert.Equal(t, fuzzyScore("a", "Alpha"), fuzzyScore("A", "alpha"))

	exact := fuzzyScore("alpha", "Alpha")
	partial := fuzzyScore("alp", "Alpha")
	weak := fuzzyScore("a", "Alpha")
	require.Greater(t, exact, partial)
	require.Greater(t, partial, weak)
	require.Greater(t, fuzzyScore("Alpha", "Alpha"), fuzzyScore("Alpha", "Alpha Deluxe"))
}

func TestSearchCaseInsensitive(t *testing.T) {
	t.Run("artists", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()

		lowerArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
			Name: "пошлая", Aliases: []string{"тихий омут"},
		})
		require.NoError(t, err)
		_, err = s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Пошлая Группа"})
		require.NoError(t, err)
		upperArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "ГРОМ"})
		require.NoError(t, err)
		latinArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
			Name: "ALPHA", Aliases: []string{"QUEEN"},
		})
		require.NoError(t, err)

		for _, tc := range []struct {
			query  string
			wantID int32
		}{
			{"ПОШЛАЯ", lowerArtist.ID},
			{"пошлая", lowerArtist.ID},
			{"ПОШЛ", lowerArtist.ID},
			{"тихий омут", lowerArtist.ID},
			{"ТИХИЙ ОМУТ", lowerArtist.ID},
			{"гром", upperArtist.ID},
			{"ГРОМ", upperArtist.ID},
			{"alpha", latinArtist.ID},
			{"ALPHA", latinArtist.ID},
			{"alp", latinArtist.ID},
			{"queen", latinArtist.ID},
			{"QUEEN", latinArtist.ID},
		} {
			t.Run(tc.query, func(t *testing.T) {
				got, err := s.SearchArtists(ctx, tc.query)
				require.NoError(t, err)
				require.NotEmpty(t, got)
				assert.Equal(t, tc.wantID, got[0].ID)
			})
		}
	})

	t.Run("albums", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)

		lowerAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "пошлая луна", ArtistIDs: []int32{artist.ID}, Aliases: []string{"тихий омут"},
		})
		require.NoError(t, err)
		exactAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "Пошлая", ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		upperAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "ГРОМ", ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		latinAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "Café Noir", ArtistIDs: []int32{artist.ID}, Aliases: []string{"QUEEN"},
		})
		require.NoError(t, err)

		for _, tc := range []struct {
			query  string
			wantID int32
		}{
			{"ПОШЛАЯ", exactAlbum.ID},
			{"пошлая", exactAlbum.ID},
			{"ПОШЛ", exactAlbum.ID},
			{"тихий омут", lowerAlbum.ID},
			{"ТИХИЙ ОМУТ", lowerAlbum.ID},
			{"гром", upperAlbum.ID},
			{"ГРОМ", upperAlbum.ID},
			{"café noir", latinAlbum.ID},
			{"CAFÉ NOIR", latinAlbum.ID},
			{"queen", latinAlbum.ID},
			{"QUEEN", latinAlbum.ID},
		} {
			t.Run(tc.query, func(t *testing.T) {
				got, err := s.SearchAlbums(ctx, tc.query)
				require.NoError(t, err)
				require.NotEmpty(t, got)
				assert.Equal(t, tc.wantID, got[0].ID)
			})
		}
	})

	t.Run("tracks", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)

		lowerTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "пошлая песня", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
			Aliases: []string{"тихий омут"},
		})
		require.NoError(t, err)
		exactTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Пошлая", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		upperTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "ГРОМ", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		latinTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Café Noir", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
			Aliases: []string{"QUEEN"},
		})
		require.NoError(t, err)

		for _, tc := range []struct {
			query  string
			wantID int32
		}{
			{"ПОШЛАЯ", exactTrack.ID},
			{"пошлая", exactTrack.ID},
			{"ПОШЛ", exactTrack.ID},
			{"тихий омут", lowerTrack.ID},
			{"ТИХИЙ ОМУТ", lowerTrack.ID},
			{"гром", upperTrack.ID},
			{"ГРОМ", upperTrack.ID},
			{"café noir", latinTrack.ID},
			{"CAFÉ NOIR", latinTrack.ID},
			{"queen", latinTrack.ID},
			{"QUEEN", latinTrack.ID},
		} {
			t.Run(tc.query, func(t *testing.T) {
				got, err := s.SearchTracks(ctx, tc.query)
				require.NoError(t, err)
				require.NotEmpty(t, got)
				assert.Equal(t, tc.wantID, got[0].ID)
			})
		}
	})
}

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
