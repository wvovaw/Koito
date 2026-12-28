package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func newCatalogTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func TestGetArtistDetails(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	mbid := uuid.New()
	image := uuid.New()
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "Artist A", MusicBrainzID: mbid, Image: image, ImageSrc: "https://example.test/a.jpg",
		Aliases: []string{"Alias One", "Alias Two"},
	})
	require.NoError(t, err)
	other, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)

	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track 1", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Duration: 120,
	})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track 2", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Duration: 30,
	})
	require.NoError(t, err)
	otherAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Other Album", ArtistIDs: []int32{other.ID}})
	require.NoError(t, err)
	otherTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Other Track", AlbumID: otherAlbum.ID, ArtistIDs: []int32{other.ID}, Duration: 60,
	})
	require.NoError(t, err)

	for _, l := range []struct {
		track int32
		at    int64
	}{
		{track1.ID, 100}, {track1.ID, 200}, {track2.ID, 300}, {otherTrack.ID, 50},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: l.track, Time: time.Unix(l.at, 0), UserID: 1}))
	}

	t.Run("by id", func(t *testing.T) {
		got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: artist.ID})
		require.NoError(t, err)
		assert.Equal(t, artist.ID, got.ID)
		assert.Equal(t, "Artist A", got.Name)
		require.NotNil(t, got.MbzID)
		assert.Equal(t, mbid, *got.MbzID)
		assert.ElementsMatch(t, []string{"Artist A", "Alias One", "Alias Two"}, got.Aliases)
		assert.Contains(t, got.Image.Small, image.String())
		assert.Equal(t, int64(3), got.ListenCount)
		assert.Equal(t, int64(270), got.TimeListened)
		assert.Equal(t, int64(100), got.FirstListen)
		assert.Equal(t, int64(1), got.AllTimeRank)
	})

	t.Run("by musicbrainz id", func(t *testing.T) {
		got, err := s.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: mbid})
		require.NoError(t, err)
		assert.Equal(t, artist.ID, got.ID)
	})

	t.Run("by canonical name and alias", func(t *testing.T) {
		got, err := s.GetArtist(ctx, db.GetArtistOpts{Name: "Artist A"})
		require.NoError(t, err)
		assert.Equal(t, artist.ID, got.ID)
		got, err = s.GetArtist(ctx, db.GetArtistOpts{Name: "Alias Two"})
		require.NoError(t, err)
		assert.Equal(t, artist.ID, got.ID)
		assert.Equal(t, "Artist A", got.Name)
	})

	t.Run("artist without listens", func(t *testing.T) {
		bare, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Bare"})
		require.NoError(t, err)
		got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: bare.ID})
		require.NoError(t, err)
		assert.Nil(t, got.MbzID)
		assert.Zero(t, got.ListenCount)
		assert.Zero(t, got.TimeListened)
		assert.Zero(t, got.FirstListen)
		assert.Zero(t, got.AllTimeRank)
	})

	t.Run("other artist rank", func(t *testing.T) {
		got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: other.ID})
		require.NoError(t, err)
		assert.Equal(t, int64(1), got.ListenCount)
		assert.Equal(t, int64(60), got.TimeListened)
		assert.Equal(t, int64(50), got.FirstListen)
		assert.Equal(t, int64(2), got.AllTimeRank)
		assert.Contains(t, got.Image.Small, uuid.Nil.String())
	})

	t.Run("not found", func(t *testing.T) {
		_, err := s.GetArtist(ctx, db.GetArtistOpts{ID: 9999})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: uuid.New()})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetArtist(ctx, db.GetArtistOpts{Name: "Missing"})
		require.ErrorIs(t, err, db.ErrNotFound)
	})

	t.Run("artists for album and track", func(t *testing.T) {
		sharedAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title: "Shared Album", ArtistIDs: []int32{artist.ID, other.ID},
		})
		require.NoError(t, err)
		albumArtists, err := s.GetArtistsForAlbum(ctx, sharedAlbum.ID)
		require.NoError(t, err)
		require.Len(t, albumArtists, 2)
		assert.Equal(t, artist.ID, albumArtists[0].ID)
		assert.True(t, albumArtists[0].IsPrimary)
		assert.Equal(t, "Artist A", albumArtists[0].Name)
		require.NotNil(t, albumArtists[0].MbzID)
		assert.Contains(t, albumArtists[0].Image.Small, image.String())
		assert.Equal(t, other.ID, albumArtists[1].ID)
		assert.False(t, albumArtists[1].IsPrimary)

		sharedTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Shared Track", AlbumID: sharedAlbum.ID, ArtistIDs: []int32{artist.ID, other.ID},
		})
		require.NoError(t, err)
		trackArtists, err := s.GetArtistsForTrack(ctx, sharedTrack.ID)
		require.NoError(t, err)
		require.Len(t, trackArtists, 2)
		assert.Equal(t, artist.ID, trackArtists[0].ID)
		assert.True(t, trackArtists[0].IsPrimary)
		assert.Equal(t, other.ID, trackArtists[1].ID)
		assert.False(t, trackArtists[1].IsPrimary)

		empty, err := s.GetArtistsForAlbum(ctx, 9999)
		require.NoError(t, err)
		assert.Empty(t, empty)
		empty, err = s.GetArtistsForTrack(ctx, 9999)
		require.NoError(t, err)
		assert.Empty(t, empty)
	})
}

func TestGetAlbumDetails(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	mbid := uuid.New()
	image := uuid.New()
	albumA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Album A", MusicBrainzID: mbid, ArtistIDs: []int32{artistA.ID, artistB.ID},
		VariousArtists: true, Image: image, ImageSrc: "https://example.test/album.jpg",
		Aliases: []string{"Album Alias"},
	})
	require.NoError(t, err)
	albumB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album B", ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)
	albumC, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album C", ArtistIDs: []int32{artistA.ID}})
	require.NoError(t, err)

	trackA, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track A", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}, Duration: 100,
	})
	require.NoError(t, err)
	trackB, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track B", AlbumID: albumB.ID, ArtistIDs: []int32{artistB.ID}, Duration: 50,
	})
	require.NoError(t, err)
	for _, l := range []struct {
		track int32
		at    int64
	}{
		{trackA.ID, 100}, {trackA.ID, 200}, {trackB.ID, 150},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: l.track, Time: time.Unix(l.at, 0), UserID: 1}))
	}

	t.Run("by id", func(t *testing.T) {
		got, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: albumA.ID})
		require.NoError(t, err)
		assert.Equal(t, albumA.ID, got.ID)
		assert.Equal(t, "Album A", got.Title)
		require.NotNil(t, got.MbzID)
		assert.Equal(t, mbid, *got.MbzID)
		assert.Contains(t, got.Image.Small, image.String())
		assert.True(t, got.VariousArtists)
		require.Len(t, got.Artists, 2)
		assert.Equal(t, artistA.ID, got.Artists[0].ID)
		assert.Equal(t, artistB.ID, got.Artists[1].ID)
		assert.Equal(t, int64(2), got.ListenCount)
		assert.Equal(t, int64(200), got.TimeListened)
		assert.Equal(t, int64(100), got.FirstListen)
		assert.Equal(t, int64(1), got.AllTimeRank)
	})

	t.Run("by musicbrainz id", func(t *testing.T) {
		got, err := s.GetAlbum(ctx, db.GetAlbumOpts{MusicBrainzID: mbid})
		require.NoError(t, err)
		assert.Equal(t, albumA.ID, got.ID)
	})

	t.Run("by artist and title or titles", func(t *testing.T) {
		got, err := s.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistA.ID, Title: "Album A"})
		require.NoError(t, err)
		assert.Equal(t, albumA.ID, got.ID)
		got, err = s.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistA.ID, Titles: []string{"Missing", "Album C"}})
		require.NoError(t, err)
		assert.Equal(t, albumC.ID, got.ID)
		got, err = s.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistB.ID, Title: "Album B"})
		require.NoError(t, err)
		assert.Equal(t, albumB.ID, got.ID)
		assert.Equal(t, int64(1), got.ListenCount)
		assert.Equal(t, int64(50), got.TimeListened)
		assert.Equal(t, int64(150), got.FirstListen)
		assert.Equal(t, int64(2), got.AllTimeRank)
	})

	t.Run("with no musicbrainz id by titles", func(t *testing.T) {
		got, err := s.GetAlbumWithNoMbzIDByTitles(ctx, artistB.ID, []string{"Album B"})
		require.NoError(t, err)
		assert.Equal(t, albumB.ID, got.ID)
		_, err = s.GetAlbumWithNoMbzIDByTitles(ctx, artistA.ID, []string{"Album A"})
		require.ErrorIs(t, err, db.ErrNotFound)

		_, err = s.GetAlbumWithNoMbzIDByTitles(ctx, 0, []string{"Album B"})
		require.ErrorContains(t, err, "insufficient information")
		_, err = s.GetAlbumWithNoMbzIDByTitles(ctx, artistB.ID, nil)
		require.ErrorContains(t, err, "insufficient information")
	})

	t.Run("not found", func(t *testing.T) {
		_, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: 9999})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetAlbum(ctx, db.GetAlbumOpts{MusicBrainzID: uuid.New()})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistA.ID, Title: "Missing"})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetAlbum(ctx, db.GetAlbumOpts{ArtistID: artistA.ID, Titles: []string{"Missing"}})
		require.ErrorIs(t, err, db.ErrNotFound)
	})
}

func TestGetTrackDetails(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	albumImage := uuid.New()
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Album", ArtistIDs: []int32{artistA.ID}, Image: albumImage, ImageSrc: "https://example.test/a.jpg",
	})
	require.NoError(t, err)
	mbid := uuid.New()
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track One", AlbumID: album.ID, ArtistIDs: []int32{artistA.ID},
		RecordingMbzID: mbid, Duration: 180, Aliases: []string{"Track Alias"},
	})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track Two", AlbumID: album.ID, ArtistIDs: []int32{artistB.ID}, Duration: 60,
	})
	require.NoError(t, err)
	for _, l := range []struct {
		track int32
		at    int64
	}{
		{track1.ID, 100}, {track1.ID, 200}, {track2.ID, 150},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: l.track, Time: time.Unix(l.at, 0), UserID: 1}))
	}

	t.Run("by id", func(t *testing.T) {
		got, err := s.GetTrack(ctx, db.GetTrackOpts{ID: track1.ID})
		require.NoError(t, err)
		assert.Equal(t, track1.ID, got.ID)
		assert.Equal(t, "Track One", got.Title)
		require.NotNil(t, got.MbzID)
		assert.Equal(t, mbid, *got.MbzID)
		assert.Equal(t, int32(180), got.Duration)
		assert.Equal(t, album.ID, got.AlbumID)
		assert.Contains(t, got.Image.Small, albumImage.String())
		require.Len(t, got.Artists, 1)
		assert.Equal(t, artistA.ID, got.Artists[0].ID)
		assert.Equal(t, int64(2), got.ListenCount)
		assert.Equal(t, int64(360), got.TimeListened)
		assert.Equal(t, int64(100), got.FirstListen)
		assert.Equal(t, int64(1), got.AllTimeRank)
	})

	t.Run("by musicbrainz id", func(t *testing.T) {
		got, err := s.GetTrack(ctx, db.GetTrackOpts{MusicBrainzID: mbid})
		require.NoError(t, err)
		assert.Equal(t, track1.ID, got.ID)
	})

	t.Run("by track info", func(t *testing.T) {
		got, err := s.GetTrack(ctx, db.GetTrackOpts{
			Title: "Track One", ReleaseID: album.ID, ArtistIDs: []int32{artistA.ID},
		})
		require.NoError(t, err)
		assert.Equal(t, track1.ID, got.ID)
		got, err = s.GetTrack(ctx, db.GetTrackOpts{
			Title: "Track Two", ReleaseID: album.ID, ArtistIDs: []int32{artistB.ID},
		})
		require.NoError(t, err)
		assert.Equal(t, track2.ID, got.ID)
		assert.Nil(t, got.MbzID)
		assert.Equal(t, int64(1), got.ListenCount)
		assert.Equal(t, int64(60), got.TimeListened)
		assert.Equal(t, int64(150), got.FirstListen)
		assert.Equal(t, int64(2), got.AllTimeRank)
	})

	t.Run("not found", func(t *testing.T) {
		_, err := s.GetTrack(ctx, db.GetTrackOpts{ID: 9999})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetTrack(ctx, db.GetTrackOpts{MusicBrainzID: uuid.New()})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetTrack(ctx, db.GetTrackOpts{
			Title: "Missing", ReleaseID: album.ID, ArtistIDs: []int32{artistA.ID},
		})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetTrack(ctx, db.GetTrackOpts{
			Title: "Track One", ReleaseID: album.ID, ArtistIDs: []int32{artistB.ID},
		})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = s.GetTrack(ctx, db.GetTrackOpts{
			Title: "Track One", ReleaseID: 9999, ArtistIDs: []int32{artistA.ID},
		})
		require.ErrorIs(t, err, db.ErrNotFound)
	})
}

func TestCatalogValidationAndUpdates(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	t.Run("save validation", func(t *testing.T) {
		_, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "   "})
		require.ErrorContains(t, err, "must not be blank")
		_, err = s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "No Artists"})
		require.ErrorContains(t, err, "ArtistIDs")
		_, err = s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Zero Artist", ArtistIDs: []int32{0}})
		require.ErrorContains(t, err, "may be 0")
		_, err = s.SaveTrack(ctx, db.SaveTrackOpts{Title: "No Artists", AlbumID: 1})
		require.ErrorContains(t, err, "ArtistIDs")
		_, err = s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Zero Artist", AlbumID: 1, ArtistIDs: []int32{0}})
		require.ErrorContains(t, err, "may be 0")
		_, err = s.SaveTrack(ctx, db.SaveTrackOpts{Title: "No Album", ArtistIDs: []int32{1}})
		require.ErrorContains(t, err, "AlbumID")
	})

	t.Run("update validation", func(t *testing.T) {
		require.ErrorContains(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{}), "artist id not specified")
		require.ErrorContains(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: 1, Image: uuid.New()}), "image source")
		require.ErrorContains(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{}), "missing album id")
		require.ErrorContains(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{ID: 1, Image: uuid.New()}), "image source")
		require.ErrorContains(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{}), "track id not specified")
	})

	t.Run("update fields", func(t *testing.T) {
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)

		artistMBID := uuid.New()
		artistImage := uuid.New()
		require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
			ID: artist.ID, MusicBrainzID: artistMBID, Image: artistImage, ImageSrc: "https://example.test/artist.jpg",
		}))
		gotArtist, err := s.GetArtist(ctx, db.GetArtistOpts{ID: artist.ID})
		require.NoError(t, err)
		require.NotNil(t, gotArtist.MbzID)
		assert.Equal(t, artistMBID, *gotArtist.MbzID)
		assert.Contains(t, gotArtist.Image.Small, artistImage.String())

		albumMBID := uuid.New()
		albumImage := uuid.New()
		require.NoError(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{
			ID: album.ID, MusicBrainzID: albumMBID, Image: albumImage, ImageSrc: "https://example.test/album.jpg",
			VariousArtistsUpdate: true, VariousArtistsValue: true,
		}))
		gotAlbum, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: album.ID})
		require.NoError(t, err)
		require.NotNil(t, gotAlbum.MbzID)
		assert.Equal(t, albumMBID, *gotAlbum.MbzID)
		assert.Contains(t, gotAlbum.Image.Small, albumImage.String())
		assert.True(t, gotAlbum.VariousArtists)

		require.NoError(t, s.UpdateAlbum(ctx, db.UpdateAlbumOpts{
			ID: album.ID, VariousArtistsUpdate: true, VariousArtistsValue: false,
		}))
		gotAlbum, err = s.GetAlbum(ctx, db.GetAlbumOpts{ID: album.ID})
		require.NoError(t, err)
		assert.False(t, gotAlbum.VariousArtists)
	})
}

func TestCatalogAliasesAndAssociations(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A", Aliases: []string{"Alias One", "Alias Two"}})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	artistC, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist C"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Album", ArtistIDs: []int32{artistA.ID}, Aliases: []string{"Album Alias"},
	})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artistA.ID}, Aliases: []string{"Track Alias"},
	})
	require.NoError(t, err)

	t.Run("artist aliases", func(t *testing.T) {
		aliases, err := s.GetAllArtistAliases(ctx, artistA.ID)
		require.NoError(t, err)
		require.Len(t, aliases, 3)
		require.NoError(t, s.SaveArtistAliases(ctx, artistA.ID, []string{"Manual Alias"}, "Manual"))
		require.NoError(t, s.DeleteArtistAlias(ctx, artistA.ID, "Alias Two"))
		require.ErrorIs(t, s.DeleteArtistAlias(ctx, artistA.ID, "Artist A"), db.ErrNotFound)

		require.ErrorContains(t, s.SaveArtistAliases(ctx, artistA.ID, []string{"New", " "}, "Manual"), "blank")
		aliases, err = s.GetAllArtistAliases(ctx, artistA.ID)
		require.NoError(t, err)
		require.Len(t, aliases, 3)

		require.NoError(t, s.SetPrimaryArtistAlias(ctx, artistA.ID, "Alias One"))
		require.NoError(t, s.SetPrimaryArtistAlias(ctx, artistA.ID, "Alias One"))
		require.ErrorIs(t, s.SetPrimaryArtistAlias(ctx, artistA.ID, "Missing"), db.ErrNotFound)
		aliases, err = s.GetAllArtistAliases(ctx, artistA.ID)
		require.NoError(t, err)
		byName := aliasMap(aliases)
		assert.True(t, byName["Alias One"].Primary)
		assert.False(t, byName["Artist A"].Primary)
		got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: artistA.ID})
		require.NoError(t, err)
		assert.Equal(t, "Alias One", got.Name)
	})

	t.Run("album aliases", func(t *testing.T) {
		require.NoError(t, s.SaveAlbumAliases(ctx, album.ID, []string{"Manual Album Alias"}, "Manual"))
		require.NoError(t, s.DeleteAlbumAlias(ctx, album.ID, "Album Alias"))
		require.ErrorIs(t, s.DeleteAlbumAlias(ctx, album.ID, "Album"), db.ErrNotFound)
		require.ErrorContains(t, s.SaveAlbumAliases(ctx, album.ID, []string{"New", " "}, "Manual"), "blank")
		require.NoError(t, s.SetPrimaryAlbumAlias(ctx, album.ID, "Manual Album Alias"))
		require.NoError(t, s.SetPrimaryAlbumAlias(ctx, album.ID, "Manual Album Alias"))
		require.ErrorIs(t, s.SetPrimaryAlbumAlias(ctx, album.ID, "Missing"), db.ErrNotFound)
		aliases, err := s.GetAllAlbumAliases(ctx, album.ID)
		require.NoError(t, err)
		byName := aliasMap(aliases)
		assert.True(t, byName["Manual Album Alias"].Primary)
		assert.False(t, byName["Album"].Primary)
		got, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: album.ID})
		require.NoError(t, err)
		assert.Equal(t, "Manual Album Alias", got.Title)
	})

	t.Run("track aliases", func(t *testing.T) {
		require.NoError(t, s.SaveTrackAliases(ctx, track.ID, []string{"Manual Track Alias"}, "Manual"))
		require.NoError(t, s.DeleteTrackAlias(ctx, track.ID, "Track Alias"))
		require.ErrorIs(t, s.DeleteTrackAlias(ctx, track.ID, "Track"), db.ErrNotFound)
		require.ErrorContains(t, s.SaveTrackAliases(ctx, track.ID, []string{"New", " "}, "Manual"), "blank")
		require.NoError(t, s.SetPrimaryTrackAlias(ctx, track.ID, "Manual Track Alias"))
		require.NoError(t, s.SetPrimaryTrackAlias(ctx, track.ID, "Manual Track Alias"))
		require.ErrorIs(t, s.SetPrimaryTrackAlias(ctx, track.ID, "Missing"), db.ErrNotFound)
		aliases, err := s.GetAllTrackAliases(ctx, track.ID)
		require.NoError(t, err)
		byName := aliasMap(aliases)
		assert.True(t, byName["Manual Track Alias"].Primary)
		assert.False(t, byName["Track"].Primary)
		got, err := s.GetTrack(ctx, db.GetTrackOpts{ID: track.ID})
		require.NoError(t, err)
		assert.Equal(t, "Manual Track Alias", got.Title)
	})

	t.Run("album artist associations and primary toggle", func(t *testing.T) {
		require.NoError(t, s.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{
			AlbumID: album.ID, ArtistIDs: []int32{artistB.ID, artistB.ID},
		}))
		artists, err := s.GetArtistsForAlbum(ctx, album.ID)
		require.NoError(t, err)
		require.Len(t, artists, 2)
		assert.Equal(t, artistA.ID, artists[0].ID)
		assert.True(t, artists[0].IsPrimary)
		assert.Equal(t, artistB.ID, artists[1].ID)
		assert.False(t, artists[1].IsPrimary)

		require.NoError(t, s.SetPrimaryAlbumArtist(ctx, album.ID, artistB.ID, true))
		require.NoError(t, s.SetPrimaryAlbumArtist(ctx, album.ID, artistB.ID, true))
		artists, err = s.GetArtistsForAlbum(ctx, album.ID)
		require.NoError(t, err)
		require.Len(t, artists, 2)
		assert.Equal(t, artistB.ID, artists[0].ID)
		assert.True(t, artists[0].IsPrimary)
		assert.Equal(t, artistA.ID, artists[1].ID)
		assert.False(t, artists[1].IsPrimary)
		require.ErrorIs(t, s.SetPrimaryAlbumArtist(ctx, album.ID, artistC.ID, true), db.ErrNotFound)

		require.Error(t, s.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{
			AlbumID: 9999, ArtistIDs: []int32{artistC.ID},
		}))
		require.Error(t, s.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{
			AlbumID: album.ID, ArtistIDs: []int32{9999},
		}))
	})

	t.Run("track artist associations and primary toggle", func(t *testing.T) {
		require.NoError(t, s.AddArtistsToTrack(ctx, db.AddArtistsToTrackOpts{
			TrackID: track.ID, ArtistIDs: []int32{artistB.ID, artistB.ID},
		}))
		artists, err := s.GetArtistsForTrack(ctx, track.ID)
		require.NoError(t, err)
		require.Len(t, artists, 2)
		assert.Equal(t, artistA.ID, artists[0].ID)
		assert.True(t, artists[0].IsPrimary)
		assert.Equal(t, artistB.ID, artists[1].ID)
		assert.False(t, artists[1].IsPrimary)

		require.NoError(t, s.SetPrimaryTrackArtist(ctx, track.ID, artistB.ID, true))
		require.NoError(t, s.SetPrimaryTrackArtist(ctx, track.ID, artistB.ID, true))
		artists, err = s.GetArtistsForTrack(ctx, track.ID)
		require.NoError(t, err)
		require.Len(t, artists, 2)
		assert.Equal(t, artistB.ID, artists[0].ID)
		assert.True(t, artists[0].IsPrimary)
		assert.Equal(t, artistA.ID, artists[1].ID)
		assert.False(t, artists[1].IsPrimary)
		require.ErrorIs(t, s.SetPrimaryTrackArtist(ctx, track.ID, artistC.ID, true), db.ErrNotFound)

		require.Error(t, s.AddArtistsToTrack(ctx, db.AddArtistsToTrackOpts{
			TrackID: 9999, ArtistIDs: []int32{artistC.ID},
		}))
		require.Error(t, s.AddArtistsToTrack(ctx, db.AddArtistsToTrackOpts{
			TrackID: track.ID, ArtistIDs: []int32{9999},
		}))
	})
}

func TestTopPaginatedCatalog(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	artistC, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist C"})
	require.NoError(t, err)
	albumImage := uuid.New()
	albumA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Album A", ArtistIDs: []int32{artistA.ID}, Image: albumImage, ImageSrc: "https://example.test/a.jpg",
	})
	require.NoError(t, err)
	albumB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album B", ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)
	albumC, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album C", ArtistIDs: []int32{artistC.ID}})
	require.NoError(t, err)
	trackA, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track A", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}, Duration: 100,
	})
	require.NoError(t, err)
	trackB, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track B", AlbumID: albumB.ID, ArtistIDs: []int32{artistB.ID}, Duration: 200,
	})
	require.NoError(t, err)
	trackC, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track C", AlbumID: albumC.ID, ArtistIDs: []int32{artistC.ID}, Duration: 300,
	})
	require.NoError(t, err)

	for _, l := range []struct {
		track int32
		at    int64
	}{
		{trackA.ID, 100}, {trackA.ID, 200}, {trackA.ID, 300},
		{trackB.ID, 100}, {trackB.ID, 200},
		{trackC.ID, 100},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: l.track, Time: time.Unix(l.at, 0), UserID: 1}))
	}

	allTime := db.Timeframe{Period: db.PeriodAllTime}

	t.Run("top artists pagination", func(t *testing.T) {
		page, err := s.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Limit: 2, Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(3), page.TotalCount)
		assert.Equal(t, int32(2), page.ItemsPerPage)
		assert.Equal(t, int32(1), page.CurrentPage)
		assert.True(t, page.HasNextPage)
		require.Len(t, page.Items, 2)
		assert.Equal(t, artistA.ID, page.Items[0].Item.ID)
		assert.Equal(t, int64(3), page.Items[0].Item.ListenCount)
		assert.Equal(t, int64(1), page.Items[0].Rank)
		assert.Equal(t, artistB.ID, page.Items[1].Item.ID)
		assert.Equal(t, int64(2), page.Items[1].Item.ListenCount)
		assert.Equal(t, int64(2), page.Items[1].Rank)

		page, err = s.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Limit: 2, Page: 2, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(3), page.TotalCount)
		assert.False(t, page.HasNextPage)
		require.Len(t, page.Items, 1)
		assert.Equal(t, artistC.ID, page.Items[0].Item.ID)
		assert.Equal(t, int64(1), page.Items[0].Item.ListenCount)
		assert.Equal(t, int64(3), page.Items[0].Rank)

		page, err = s.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int32(20), page.ItemsPerPage)
		assert.Len(t, page.Items, 3)
	})

	t.Run("top albums pagination and filters", func(t *testing.T) {
		page, err := s.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{Limit: 1, Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(3), page.TotalCount)
		assert.True(t, page.HasNextPage)
		require.Len(t, page.Items, 1)
		assert.Equal(t, albumA.ID, page.Items[0].Item.ID)
		assert.Equal(t, "Album A", page.Items[0].Item.Title)
		assert.Equal(t, int64(3), page.Items[0].Item.ListenCount)
		assert.Equal(t, int64(1), page.Items[0].Rank)
		assert.Contains(t, page.Items[0].Item.Image.Small, albumImage.String())
		require.Len(t, page.Items[0].Item.Artists, 1)
		assert.Equal(t, artistA.ID, page.Items[0].Item.Artists[0].ID)

		page, err = s.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{
			Limit: 10, Page: 1, Timeframe: allTime, ArtistID: int(artistB.ID),
		})
		require.NoError(t, err)
		assert.Equal(t, int64(1), page.TotalCount)
		require.Len(t, page.Items, 1)
		assert.Equal(t, albumB.ID, page.Items[0].Item.ID)
	})

	t.Run("top tracks pagination and filters", func(t *testing.T) {
		page, err := s.GetTopTracksPaginated(ctx, db.GetItemsOpts{Limit: 1, Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(3), page.TotalCount)
		assert.True(t, page.HasNextPage)
		require.Len(t, page.Items, 1)
		assert.Equal(t, trackA.ID, page.Items[0].Item.ID)
		assert.Equal(t, "Track A", page.Items[0].Item.Title)
		assert.Equal(t, int64(3), page.Items[0].Item.ListenCount)
		assert.Equal(t, int64(1), page.Items[0].Rank)
		assert.Contains(t, page.Items[0].Item.Image.Small, albumImage.String())
		require.Len(t, page.Items[0].Item.Artists, 1)
		assert.Equal(t, artistA.ID, page.Items[0].Item.Artists[0].ID)

		page, err = s.GetTopTracksPaginated(ctx, db.GetItemsOpts{
			Limit: 10, Page: 1, Timeframe: allTime, AlbumID: int(albumB.ID),
		})
		require.NoError(t, err)
		assert.Equal(t, int64(1), page.TotalCount)
		require.Len(t, page.Items, 1)
		assert.Equal(t, trackB.ID, page.Items[0].Item.ID)

		page, err = s.GetTopTracksPaginated(ctx, db.GetItemsOpts{
			Limit: 10, Page: 1, Timeframe: allTime, ArtistID: int(artistC.ID),
		})
		require.NoError(t, err)
		assert.Equal(t, int64(1), page.TotalCount)
		require.Len(t, page.Items, 1)
		assert.Equal(t, trackC.ID, page.Items[0].Item.ID)
	})

	t.Run("timeframe filter", func(t *testing.T) {
		tf := db.Timeframe{FromUnix: 250, ToUnix: 300}
		artists, err := s.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: tf})
		require.NoError(t, err)
		assert.Equal(t, int64(1), artists.TotalCount)
		require.Len(t, artists.Items, 1)
		assert.Equal(t, artistA.ID, artists.Items[0].Item.ID)
		assert.Equal(t, int64(1), artists.Items[0].Item.ListenCount)

		albums, err := s.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: tf})
		require.NoError(t, err)
		assert.Equal(t, int64(1), albums.TotalCount)
		require.Len(t, albums.Items, 1)
		assert.Equal(t, albumA.ID, albums.Items[0].Item.ID)
		assert.Equal(t, int64(1), albums.Items[0].Item.ListenCount)

		tracks, err := s.GetTopTracksPaginated(ctx, db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: tf})
		require.NoError(t, err)
		assert.Equal(t, int64(1), tracks.TotalCount)
		require.Len(t, tracks.Items, 1)
		assert.Equal(t, trackA.ID, tracks.Items[0].Item.ID)
		assert.Equal(t, int64(1), tracks.Items[0].Item.ListenCount)
	})

	t.Run("page past end returns empty slice", func(t *testing.T) {
		opts := db.GetItemsOpts{Limit: 2, Page: 5, Timeframe: allTime}
		artists, err := s.GetTopArtistsPaginated(ctx, opts)
		require.NoError(t, err)
		assert.NotNil(t, artists.Items)
		assert.Empty(t, artists.Items)
		assert.False(t, artists.HasNextPage)

		albums, err := s.GetTopAlbumsPaginated(ctx, opts)
		require.NoError(t, err)
		assert.NotNil(t, albums.Items)
		assert.Empty(t, albums.Items)
		assert.False(t, albums.HasNextPage)

		tracks, err := s.GetTopTracksPaginated(ctx, opts)
		require.NoError(t, err)
		assert.NotNil(t, tracks.Items)
		assert.Empty(t, tracks.Items)
		assert.False(t, tracks.HasNextPage)
	})
}

func seedMergeArtists(t *testing.T) (*Sqlite, *models.Artist, *models.Artist, map[string]int32, uuid.UUID, uuid.UUID) {
	t.Helper()
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	fromImage := uuid.New()
	toImage := uuid.New()
	from, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "From", Image: fromImage, ImageSrc: "FromSource", Aliases: []string{"From Alias"},
	})
	require.NoError(t, err)
	to, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "To", Image: toImage, ImageSrc: "ToSource",
	})
	require.NoError(t, err)

	albumFrom, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "From Album", ArtistIDs: []int32{from.ID}})
	require.NoError(t, err)
	albumTo, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "To Album", ArtistIDs: []int32{to.ID}})
	require.NoError(t, err)
	trackOnlyFrom, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Only From", AlbumID: albumFrom.ID, ArtistIDs: []int32{from.ID}, Duration: 10,
	})
	require.NoError(t, err)
	trackShared, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Shared", AlbumID: albumTo.ID, ArtistIDs: []int32{from.ID, to.ID}, Duration: 20,
	})
	require.NoError(t, err)
	trackOnlyTo, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Only To", AlbumID: albumTo.ID, ArtistIDs: []int32{to.ID}, Duration: 30,
	})
	require.NoError(t, err)
	for i, trackID := range []int32{trackOnlyFrom.ID, trackShared.ID, trackOnlyTo.ID} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: trackID, Time: time.Unix(int64(100+i*100), 0), UserID: 1,
		}))
	}
	return s, from, to, map[string]int32{
		"albumFrom": albumFrom.ID,
		"albumTo":   albumTo.ID,
		"onlyFrom":  trackOnlyFrom.ID,
		"shared":    trackShared.ID,
		"onlyTo":    trackOnlyTo.ID,
	}, fromImage, toImage
}

func TestMergeArtists(t *testing.T) {
	tests := []struct {
		name         string
		replaceImage bool
		useFromImage bool
	}{
		{name: "replace image", replaceImage: true, useFromImage: true},
		{name: "keep target image", replaceImage: false, useFromImage: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, from, to, ids, fromImage, toImage := seedMergeArtists(t)
			ctx := context.Background()

			require.NoError(t, s.MergeArtists(ctx, from.ID, to.ID, tt.replaceImage, false))

			_, err := s.GetArtist(ctx, db.GetArtistOpts{ID: from.ID})
			require.ErrorIs(t, err, db.ErrNotFound)
			gotTo, err := s.GetArtist(ctx, db.GetArtistOpts{ID: to.ID})
			require.NoError(t, err)
			assert.Equal(t, "To", gotTo.Name)
			assert.ElementsMatch(t, []string{"To", "From", "From Alias"}, gotTo.Aliases)
			aliases, err := s.GetAllArtistAliases(ctx, to.ID)
			require.NoError(t, err)
			byName := aliasMap(aliases)
			require.Len(t, byName, 3)
			assert.True(t, byName["To"].Primary)
			assert.Equal(t, "Canonical", byName["To"].Source)
			assert.False(t, byName["From"].Primary)
			assert.False(t, byName["From Alias"].Primary)
			assert.Equal(t, int64(3), gotTo.ListenCount)
			wantImage := toImage
			if tt.useFromImage {
				wantImage = fromImage
			}
			assert.Contains(t, gotTo.Image.Small, wantImage.String())

			count, err := s.Count(`SELECT COUNT(*) FROM artist_aliases WHERE artist_id = ?`, from.ID)
			require.NoError(t, err)
			assert.Zero(t, count)
			count, err = s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ?`, from.ID)
			require.NoError(t, err)
			assert.Zero(t, count)
			count, err = s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ?`, to.ID)
			require.NoError(t, err)
			assert.Equal(t, 3, count)

			for name, trackID := range ids {
				if name == "albumFrom" || name == "albumTo" {
					continue
				}
				artists, err := s.GetArtistsForTrack(ctx, trackID)
				require.NoError(t, err)
				require.Len(t, artists, 1, name)
				assert.Equal(t, to.ID, artists[0].ID, name)
			}

			count, err = s.Count(`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ? AND release_id = ?`, to.ID, ids["albumFrom"])
			require.NoError(t, err)
			assert.Equal(t, 1, count)
			count, err = s.Count(`SELECT COUNT(*) FROM listens`)
			require.NoError(t, err)
			assert.Equal(t, 3, count)
		})
	}
}

func TestMergeArtistsCopiesAliasesWithDedupAndKeepsTargetPrimary(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	from, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "poshlaja molly", Aliases: []string{"Shared Alias", "Source Alias"},
	})
	require.NoError(t, err)
	to, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "Пошлая Молли", Aliases: []string{"Shared Alias", "Target Alias"},
	})
	require.NoError(t, err)
	require.NoError(t, s.Exec(
		`UPDATE artist_aliases SET source = 'Manual' WHERE artist_id = ? AND alias = 'Shared Alias'`,
		from.ID,
	))

	require.NoError(t, s.MergeArtists(ctx, from.ID, to.ID, false, false))

	got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: to.ID})
	require.NoError(t, err)
	assert.Equal(t, "Пошлая Молли", got.Name)
	assert.ElementsMatch(t, []string{
		"Пошлая Молли", "poshlaja molly", "Shared Alias", "Source Alias", "Target Alias",
	}, got.Aliases)

	aliases, err := s.GetAllArtistAliases(ctx, to.ID)
	require.NoError(t, err)
	byName := aliasMap(aliases)
	require.Len(t, byName, 5)
	assert.True(t, byName["Пошлая Молли"].Primary)
	assert.Equal(t, "Canonical", byName["Пошлая Молли"].Source)
	assert.False(t, byName["poshlaja molly"].Primary)
	assert.Equal(t, "Canonical", byName["poshlaja molly"].Source)
	assert.Equal(t, "MusicBrainz", byName["Shared Alias"].Source)
	assert.False(t, byName["Shared Alias"].Primary)
	count, err := s.Count(
		`SELECT COUNT(*) FROM artist_aliases WHERE artist_id = ? AND alias = 'Shared Alias'`, to.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestMergeArtistsPreservesPrimaryAssociations(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	from, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "From"})
	require.NoError(t, err)
	to, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "To"})
	require.NoError(t, err)
	third, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Third"})
	require.NoError(t, err)

	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Shared Album", ArtistIDs: []int32{from.ID}})
	require.NoError(t, err)
	sharedTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "From Primary", AlbumID: album.ID, ArtistIDs: []int32{from.ID, to.ID},
	})
	require.NoError(t, err)
	thirdPrimaryTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Third Primary", AlbumID: album.ID, ArtistIDs: []int32{from.ID, to.ID, third.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.Exec(
		`UPDATE artist_tracks SET is_primary = 0 WHERE track_id = ? AND artist_id IN (?, ?, ?)`,
		thirdPrimaryTrack.ID, from.ID, to.ID, third.ID,
	))
	require.NoError(t, s.Exec(
		`UPDATE artist_tracks SET is_primary = 1 WHERE track_id = ? AND artist_id = ?`,
		thirdPrimaryTrack.ID, third.ID,
	))
	require.NoError(t, s.Exec(`UPDATE artist_releases SET is_primary = 0 WHERE release_id = ?`, album.ID))
	require.NoError(t, s.Exec(
		`UPDATE artist_releases SET is_primary = 1 WHERE release_id = ? AND artist_id = ?`, album.ID, from.ID,
	))
	require.NoError(t, s.Exec(
		`UPDATE artist_tracks SET is_primary = 1 WHERE track_id = ? AND artist_id = ?`,
		thirdPrimaryTrack.ID, from.ID,
	))

	require.NoError(t, s.MergeArtists(ctx, from.ID, to.ID, false, false))

	var sharedPrimary int
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_tracks WHERE artist_id = ? AND track_id = ?`, to.ID, sharedTrack.ID,
	).Scan(&sharedPrimary))
	assert.Equal(t, 1, sharedPrimary)

	var thirdPrimary int
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_tracks WHERE artist_id = ? AND track_id = ?`, third.ID, thirdPrimaryTrack.ID,
	).Scan(&thirdPrimary))
	assert.Equal(t, 1, thirdPrimary)
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_tracks WHERE artist_id = ? AND track_id = ?`, to.ID, thirdPrimaryTrack.ID,
	).Scan(&sharedPrimary))
	assert.Equal(t, 0, sharedPrimary, "target must not become a second primary when another primary exists")

	var releasePrimary int
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_releases WHERE artist_id = ? AND release_id = ?`, to.ID, album.ID,
	).Scan(&releasePrimary))
	assert.Equal(t, 1, releasePrimary)
}

func TestMergeArtistsPreservesUnlistenedSourceAlbumsAndTracks(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	from, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "From"})
	require.NoError(t, err)
	to, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "To"})
	require.NoError(t, err)

	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Only From Album", ArtistIDs: []int32{from.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Only From Track", AlbumID: album.ID, ArtistIDs: []int32{from.ID}, Duration: 40,
	})
	require.NoError(t, err)

	require.NoError(t, s.MergeArtists(ctx, from.ID, to.ID, false, false))

	exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = ?)`, album.ID)
	require.NoError(t, err)
	assert.True(t, exists)
	exists, err = s.RowExists(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ?)`, track.ID)
	require.NoError(t, err)
	assert.True(t, exists)
	count, err := s.Count(
		`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ? AND track_id = ?`, to.ID, track.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	count, err = s.Count(
		`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ? AND release_id = ?`, to.ID, album.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestMergeArtistsTransfersMbidAndResolution(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	mbid := uuid.New()

	source, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:          "ПОШЛАЯ МОЛЛИ",
		MusicBrainzID: mbid,
		Aliases:       []string{"Poshlaya Molly", "Source Alias"},
		Country:       models.ArtistCountry{Country: "RU", Source: db.InformationSourceMusicBrainz},
		Resolution:    models.ArtistResolution{Status: models.ArtistResolutionResolved},
	})
	require.NoError(t, err)
	target, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name: "Poshlaja Molli", Aliases: []string{"Target Alias"},
	})
	require.NoError(t, err)
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: target.ID,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{{MbzID: uuid.New(), Name: "Candidate", Position: 0}},
			FetchedAt:  time.Unix(1000, 0),
		},
	}))

	sourceAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Source Album", ArtistIDs: []int32{source.ID}})
	require.NoError(t, err)
	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Source Track", AlbumID: sourceAlbum.ID, ArtistIDs: []int32{source.ID}, Duration: 30,
	})
	require.NoError(t, err)
	targetAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Target Album", ArtistIDs: []int32{target.ID}})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Target Track", AlbumID: targetAlbum.ID, ArtistIDs: []int32{target.ID}, Duration: 40,
	})
	require.NoError(t, err)
	for i, trackID := range []int32{sourceTrack.ID, targetTrack.ID} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: trackID, Time: time.Unix(int64(100+i*100), 0), UserID: 1,
		}))
	}

	require.NoError(t, s.MergeArtists(ctx, source.ID, target.ID, false, true))

	_, err = s.GetArtist(ctx, db.GetArtistOpts{ID: source.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: target.ID})
	require.NoError(t, err)
	assert.Equal(t, "Poshlaja Molli", got.Name)
	require.NotNil(t, got.MbzID)
	assert.Equal(t, mbid, *got.MbzID)
	assert.Equal(t, "RU", got.Country)
	assert.Equal(t, db.InformationSourceMusicBrainz, got.Source)
	assert.Equal(t, models.ArtistResolutionResolved, got.Status)
	assert.Nil(t, got.Reason)
	assert.ElementsMatch(t, []string{
		"Poshlaja Molli", "Target Alias", "ПОШЛАЯ МОЛЛИ", "Poshlaya Molly", "Source Alias",
	}, got.Aliases)
	aliases, err := s.GetAllArtistAliases(ctx, target.ID)
	require.NoError(t, err)
	byName := aliasMap(aliases)
	require.Len(t, byName, 5)
	assert.True(t, byName["Poshlaja Molli"].Primary)
	assert.False(t, byName["ПОШЛАЯ МОЛЛИ"].Primary)
	assert.Equal(t, int64(2), got.ListenCount)
	count, err := s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ?`, target.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	count, err = s.Count(`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ?`, target.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	count, err = s.Count(`SELECT COUNT(*) FROM listens`)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	candidates, fetchedAt, err := s.GetArtistResolutionCandidates(ctx, target.ID)
	require.NoError(t, err)
	assert.Empty(t, candidates)
	assert.Nil(t, fetchedAt)
}

func TestMergeArtistsTransferMbidRequiresSourceMbid(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	source, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source"})
	require.NoError(t, err)
	target, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target"})
	require.NoError(t, err)

	err = s.MergeArtists(ctx, source.ID, target.ID, false, true)
	require.ErrorIs(t, err, db.ErrInvalidInput)

	gotSource, err := s.GetArtist(ctx, db.GetArtistOpts{ID: source.ID})
	require.NoError(t, err)
	assert.Nil(t, gotSource.MbzID)
	gotTarget, err := s.GetArtist(ctx, db.GetArtistOpts{ID: target.ID})
	require.NoError(t, err)
	assert.Nil(t, gotTarget.MbzID)
}

func TestMergeArtistsRejectsSelfMergeWithoutChanges(t *testing.T) {
	s, from, to, ids, _, _ := seedMergeArtists(t)
	ctx := context.Background()

	beforeAliases, err := s.GetAllArtistAliases(ctx, from.ID)
	require.NoError(t, err)
	require.NotEmpty(t, beforeAliases)
	beforeTracks, err := s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ?`, from.ID)
	require.NoError(t, err)
	beforeReleases, err := s.Count(`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ?`, from.ID)
	require.NoError(t, err)

	err = s.MergeArtists(ctx, from.ID, from.ID, true, true)
	require.ErrorIs(t, err, db.ErrInvalidInput)
	assert.Contains(t, err.Error(), "source and target artists must differ")

	gotFrom, err := s.GetArtist(ctx, db.GetArtistOpts{ID: from.ID})
	require.NoError(t, err)
	assert.Equal(t, "From", gotFrom.Name)
	assert.ElementsMatch(t, []string{"From", "From Alias"}, gotFrom.Aliases)
	gotTo, err := s.GetArtist(ctx, db.GetArtistOpts{ID: to.ID})
	require.NoError(t, err)
	assert.Equal(t, "To", gotTo.Name)
	afterAliases, err := s.GetAllArtistAliases(ctx, from.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, beforeAliases, afterAliases)
	afterTracks, err := s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE artist_id = ?`, from.ID)
	require.NoError(t, err)
	assert.Equal(t, beforeTracks, afterTracks)
	afterReleases, err := s.Count(`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ?`, from.ID)
	require.NoError(t, err)
	assert.Equal(t, beforeReleases, afterReleases)
	artists, err := s.GetArtistsForTrack(ctx, ids["onlyFrom"])
	require.NoError(t, err)
	require.Len(t, artists, 1)
	assert.Equal(t, from.ID, artists[0].ID)
	count, err := s.Count(`SELECT COUNT(*) FROM listens`)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestMergeArtistsRollsBackOnFailure(t *testing.T) {
	s, from, to, ids, _, toImage := seedMergeArtists(t)
	ctx := context.Background()
	require.Equal(t, "To", func() string {
		got, err := s.GetArtist(ctx, db.GetArtistOpts{ID: to.ID})
		require.NoError(t, err)
		return got.Name
	}())

	require.NoError(t, s.Exec(fmt.Sprintf(
		`CREATE TRIGGER fail_merge_artists BEFORE DELETE ON artists WHEN OLD.id = %d BEGIN SELECT RAISE(ABORT, 'merge artist boom'); END`,
		from.ID)))

	err := s.MergeArtists(ctx, from.ID, to.ID, true, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "merge artist boom")

	gotFrom, err := s.GetArtist(ctx, db.GetArtistOpts{ID: from.ID})
	require.NoError(t, err)
	assert.Equal(t, "From", gotFrom.Name)
	assert.ElementsMatch(t, []string{"From", "From Alias"}, gotFrom.Aliases)
	gotTo, err := s.GetArtist(ctx, db.GetArtistOpts{ID: to.ID})
	require.NoError(t, err)
	assert.Contains(t, gotTo.Image.Small, toImage.String(), "target image update must roll back")

	artists, err := s.GetArtistsForTrack(ctx, ids["onlyFrom"])
	require.NoError(t, err)
	require.Len(t, artists, 1)
	assert.Equal(t, from.ID, artists[0].ID)
}

func TestMergeAlbumsReplaceImageAndArtists(t *testing.T) {
	for _, tt := range []struct {
		name         string
		replaceImage bool
		useFromImage bool
	}{
		{name: "replace image", replaceImage: true, useFromImage: true},
		{name: "keep target image", replaceImage: false, useFromImage: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newCatalogTestDB(t)
			ctx := context.Background()
			require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

			artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
			require.NoError(t, err)
			artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
			require.NoError(t, err)
			fromImage := uuid.New()
			toImage := uuid.New()
			from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
				Title: "From", ArtistIDs: []int32{artistA.ID}, Image: fromImage, ImageSrc: "From",
			})
			require.NoError(t, err)
			to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
				Title: "To", ArtistIDs: []int32{artistB.ID}, Image: toImage, ImageSrc: "To",
			})
			require.NoError(t, err)
			trackFrom, err := s.SaveTrack(ctx, db.SaveTrackOpts{
				Title: "From Track", AlbumID: from.ID, ArtistIDs: []int32{artistA.ID}, Duration: 100,
			})
			require.NoError(t, err)
			trackTo, err := s.SaveTrack(ctx, db.SaveTrackOpts{
				Title: "To Track", AlbumID: to.ID, ArtistIDs: []int32{artistB.ID}, Duration: 200,
			})
			require.NoError(t, err)
			require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: trackFrom.ID, Time: time.Unix(100, 0), UserID: 1}))
			require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: trackTo.ID, Time: time.Unix(200, 0), UserID: 1}))

			require.NoError(t, s.MergeAlbums(ctx, from.ID, to.ID, tt.replaceImage))

			_, err = s.GetAlbum(ctx, db.GetAlbumOpts{ID: from.ID})
			require.ErrorIs(t, err, db.ErrNotFound)
			got, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: to.ID})
			require.NoError(t, err)
			assert.Equal(t, "To", got.Title)
			assert.Equal(t, int64(2), got.ListenCount)
			assert.Equal(t, int64(300), got.TimeListened)
			wantImage := toImage
			if tt.useFromImage {
				wantImage = fromImage
			}
			assert.Contains(t, got.Image.Small, wantImage.String())
			ids := make([]int32, 0, len(got.Artists))
			for _, artist := range got.Artists {
				ids = append(ids, artist.ID)
			}
			assert.ElementsMatch(t, []int32{artistA.ID, artistB.ID}, ids)

			artistsFrom, err := s.GetArtistsForTrack(ctx, trackFrom.ID)
			require.NoError(t, err)
			require.Len(t, artistsFrom, 1)
			assert.Equal(t, artistA.ID, artistsFrom[0].ID)
		})
	}
}

func TestMergeTracksConflictsAndRollback(t *testing.T) {
	t.Run("conflicts preserved on source track", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

		artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
		require.NoError(t, err)
		artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
		require.NoError(t, err)
		fromAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "From Album", ArtistIDs: []int32{artistA.ID}})
		require.NoError(t, err)
		toAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "To Album", ArtistIDs: []int32{artistB.ID}})
		require.NoError(t, err)
		from, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "From Track", AlbumID: fromAlbum.ID, ArtistIDs: []int32{artistA.ID},
		})
		require.NoError(t, err)
		to, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "To Track", AlbumID: toAlbum.ID, ArtistIDs: []int32{artistB.ID},
		})
		require.NoError(t, err)
		for _, l := range []struct {
			track int32
			at    int64
		}{
			{from.ID, 100}, {from.ID, 200}, {to.ID, 200}, {to.ID, 300},
		} {
			require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: l.track, Time: time.Unix(l.at, 0), UserID: 1}))
		}

		conflicts, err := s.MergeTracks(ctx, from.ID, to.ID, false)
		require.NoError(t, err)
		assert.Equal(t, int64(1), conflicts)

		var toCount, fromCount int
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, to.ID).Scan(&toCount))
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, from.ID).Scan(&fromCount))
		assert.Equal(t, 3, toCount)
		assert.Equal(t, 1, fromCount)

		exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ?)`, from.ID)
		require.NoError(t, err)
		assert.True(t, exists, "track with conflicting listens must be kept")

		artists, err := s.GetArtistsForAlbum(ctx, toAlbum.ID)
		require.NoError(t, err)
		ids := make([]int32, 0, len(artists))
		for _, artist := range artists {
			ids = append(ids, artist.ID)
		}
		assert.Equal(t, []int32{artistB.ID}, ids)

		redirects, err := s.ListTrackRedirects(ctx)
		require.NoError(t, err)
		assert.Empty(t, redirects)
	})

	t.Run("no conflicts deletes source track", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		from, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "From", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		to, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "To", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: from.ID, Time: time.Unix(100, 0), UserID: 1}))
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: to.ID, Time: time.Unix(300, 0), UserID: 1}))

		conflicts, err := s.MergeTracks(ctx, from.ID, to.ID, false)
		require.NoError(t, err)
		assert.Zero(t, conflicts)

		exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ?)`, from.ID)
		require.NoError(t, err)
		assert.False(t, exists)
		var toCount int
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, to.ID).Scan(&toCount))
		assert.Equal(t, 2, toCount)

		_, err = s.MergeTracks(ctx, to.ID, to.ID, false)
		require.ErrorContains(t, err, "must differ")
	})

	t.Run("rollback on mid-operation failure", func(t *testing.T) {
		s := newCatalogTestDB(t)
		ctx := context.Background()
		require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		from, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "From", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		to, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "To", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: from.ID, Time: time.Unix(100, 0), UserID: 1}))
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: from.ID, Time: time.Unix(200, 0), UserID: 1}))

		require.NoError(t, s.Exec(fmt.Sprintf(
			`CREATE TRIGGER fail_merge_tracks BEFORE DELETE ON tracks WHEN OLD.id = %d BEGIN SELECT RAISE(ABORT, 'merge track boom'); END`,
			from.ID)))

		conflicts, err := s.MergeTracks(ctx, from.ID, to.ID, true)
		require.Error(t, err)
		assert.Zero(t, conflicts)
		assert.Contains(t, err.Error(), "merge track boom")

		var fromCount, toCount int
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, from.ID).Scan(&fromCount))
		require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, to.ID).Scan(&toCount))
		assert.Equal(t, 2, fromCount)
		assert.Zero(t, toCount)
		redirects, err := s.ListTrackRedirects(ctx)
		require.NoError(t, err)
		assert.Empty(t, redirects)
	})
}

func TestPurgeAllData(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	require.NoError(t, s.Exec(`INSERT INTO api_keys(key, user_id, created_at) VALUES ('hash', 1, 100)`))
	require.NoError(t, s.Exec(`INSERT INTO sessions(id, user_id, created_at, expires_at) VALUES ('session', 1, 100, 200)`))

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist", Aliases: []string{"Alias"}})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1}))
	insertTrackRedirect(t, s, "Artist", "Track", "", track.ID, true)

	txErr := s.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.PurgeAllData(ctx); err != nil {
			return err
		}
		return assert.AnError
	})
	require.ErrorIs(t, txErr, assert.AnError)
	var listens int
	require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&listens))
	assert.Equal(t, 1, listens)
	exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM artists WHERE id = ?)`, artist.ID)
	require.NoError(t, err)
	assert.True(t, exists)

	require.NoError(t, s.PurgeAllData(ctx))
	require.NoError(t, s.PurgeAllData(ctx), "purge is idempotent")
	for _, table := range []string{
		"listens", "tracks", "track_aliases", "track_redirects",
		"releases", "release_aliases", "artist_releases",
		"artists", "artist_aliases", "artist_tracks",
	} {
		count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
		require.NoError(t, err)
		assert.Zero(t, count, table)
	}
	for _, table := range []string{"users", "api_keys", "sessions"} {
		count, err := s.Count(`SELECT COUNT(*) FROM ` + table)
		require.NoError(t, err)
		assert.Equal(t, 1, count, table)
	}
}

func TestGetTracksWithNoDurationButHaveMbzID(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)

	eligible := make([]int32, 0, 21)
	for i := range 21 {
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title: "Missing " + string(rune('A'+i)), AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
			RecordingMbzID: uuid.New(), Duration: 0,
		})
		require.NoError(t, err)
		eligible = append(eligible, track.ID)
	}
	_, err = s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Has Duration", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, RecordingMbzID: uuid.New(), Duration: 120,
	})
	require.NoError(t, err)
	_, err = s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "No MBID", AlbumID: album.ID, ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)

	page, err := s.GetTracksWithNoDurationButHaveMbzID(ctx, 0)
	require.NoError(t, err)
	require.Len(t, page, 20)
	gotIDs := make([]int32, 0, len(page))
	for _, track := range page {
		gotIDs = append(gotIDs, track.ID)
		assert.Zero(t, track.Duration)
		require.NotNil(t, track.MbzID)
		assert.Equal(t, album.ID, track.AlbumID)
		assert.Contains(t, track.Title, "Missing ")
	}
	assert.Equal(t, eligible[:20], gotIDs)

	next, err := s.GetTracksWithNoDurationButHaveMbzID(ctx, page[len(page)-1].ID)
	require.NoError(t, err)
	require.Len(t, next, 1)
	assert.Equal(t, eligible[20], next[0].ID)

	none, err := s.GetTracksWithNoDurationButHaveMbzID(ctx, eligible[20])
	require.NoError(t, err)
	assert.Empty(t, none)
}
