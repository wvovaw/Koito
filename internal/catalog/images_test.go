package catalog_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
)

type fakeImageProvider struct {
	artistURL      string
	albumURL       string
	artistErr      error
	albumErr       error
	artistCalls    int
	albumCalls     int
	lastArtistOpts images.ArtistImageOpts
	lastAlbumOpts  images.AlbumImageOpts
}

func (f *fakeImageProvider) GetArtistImage(ctx context.Context, opts images.ArtistImageOpts) (string, error) {
	f.artistCalls++
	f.lastArtistOpts = opts
	return f.artistURL, f.artistErr
}

func (f *fakeImageProvider) GetAlbumImage(ctx context.Context, opts images.AlbumImageOpts) (string, error) {
	f.albumCalls++
	f.lastAlbumOpts = opts
	return f.albumURL, f.albumErr
}

func (f *fakeImageProvider) Shutdown() {}

func TestSubmitListenUsesInjectedImageProvider(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()
	provider := &fakeImageProvider{
		artistURL: "https://images.example/artist.jpg",
		albumURL:  "https://images.example/album.jpg",
	}

	err := catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller:      &mbz.MbzErrorCaller{},
		ImageProvider:  provider,
		Artist:         "Test Artist",
		TrackTitle:     "Test Track",
		ReleaseTitle:   "Test Album",
		Time:           time.Now(),
		UserID:         1,
		SkipCacheImage: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, provider.artistCalls)
	require.Equal(t, 1, provider.albumCalls)
	require.Equal(t, []string{"Test Artist"}, provider.lastArtistOpts.Aliases)
	require.Equal(t, "Test Album", provider.lastAlbumOpts.Album)

	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Test Artist"})
	require.NoError(t, err)
	require.NotEmpty(t, artist.Image.Small)
	var artistSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artist.ID).Scan(&artistSrc))
	require.True(t, artistSrc.Valid)
	require.Equal(t, provider.artistURL, artistSrc.String)

	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{Title: "Test Album", ArtistID: artist.ID})
	require.NoError(t, err)
	require.NotEmpty(t, album.Image.Small)
	var albumSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM releases WHERE id = ?`, album.ID).Scan(&albumSrc))
	require.True(t, albumSrc.Valid)
	require.Equal(t, provider.albumURL, albumSrc.String)

	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestSubmitListenImageProviderErrorDoesNotBlock(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()
	provider := &fakeImageProvider{
		artistErr: errors.New("artist provider failed"),
		albumErr:  errors.New("album provider failed"),
	}

	err := catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller:      &mbz.MbzErrorCaller{},
		ImageProvider:  provider,
		Artist:         "Error Artist",
		TrackTitle:     "Error Track",
		ReleaseTitle:   "Error Album",
		Time:           time.Now(),
		UserID:         1,
		SkipCacheImage: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, provider.artistCalls)
	require.Equal(t, 1, provider.albumCalls)

	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Error Artist"})
	require.NoError(t, err)
	var artistSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artist.ID).Scan(&artistSrc))
	require.False(t, artistSrc.Valid)

	album, err := store.GetAlbum(ctx, db.GetAlbumOpts{Title: "Error Album", ArtistID: artist.ID})
	require.NoError(t, err)
	var albumSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM releases WHERE id = ?`, album.ID).Scan(&albumSrc))
	require.False(t, albumSrc.Valid)

	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestAssociateArtistsUsesInjectedImageProvider(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()
	provider := &fakeImageProvider{artistURL: "https://images.example/associate.jpg"}

	artists, err := catalog.AssociateArtists(ctx, store, catalog.AssociateArtistsOpts{
		Mbzc:           &mbz.MbzErrorCaller{},
		ImageProvider:  provider,
		ArtistName:     "Associate Artist",
		TrackTitle:     "Associate Track",
		SkipCacheImage: true,
	})
	require.NoError(t, err)
	require.Len(t, artists, 1)
	require.Equal(t, 1, provider.artistCalls)

	var artistSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artists[0].ID).Scan(&artistSrc))
	require.True(t, artistSrc.Valid)
	require.Equal(t, provider.artistURL, artistSrc.String)
}

func TestFetchMissingImagesUsesInjectedImageProvider(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()
	t.Run("artists", func(t *testing.T) {
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Backfill Artist"})
		require.NoError(t, err)
		provider := &fakeImageProvider{artistURL: "https://images.example/backfill-artist.jpg"}

		require.NoError(t, catalog.FetchMissingArtistImages(ctx, store, provider))
		require.Equal(t, 1, provider.artistCalls)

		var image, imageSrc sql.NullString
		require.NoError(t, store.QueryRow(`SELECT image, image_source FROM artists WHERE id = ?`, artist.ID).Scan(&image, &imageSrc))
		require.True(t, image.Valid)
		require.True(t, imageSrc.Valid)
		require.Equal(t, provider.artistURL, imageSrc.String)
	})
	t.Run("albums", func(t *testing.T) {
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Album Artist"})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     "Backfill Album",
			ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		provider := &fakeImageProvider{albumURL: "https://images.example/backfill-album.jpg"}

		require.NoError(t, catalog.FetchMissingAlbumImages(ctx, store, provider))
		require.Equal(t, 1, provider.albumCalls)
		require.Equal(t, "Backfill Album", provider.lastAlbumOpts.Album)
		require.Equal(t, []string{"Album Artist"}, provider.lastAlbumOpts.Artists)

		var image, imageSrc sql.NullString
		require.NoError(t, store.QueryRow(`SELECT image, image_source FROM releases WHERE id = ?`, album.ID).Scan(&image, &imageSrc))
		require.True(t, image.Valid)
		require.True(t, imageSrc.Valid)
		require.Equal(t, provider.albumURL, imageSrc.String)
	})
}

func TestNilImageProviderIsSafe(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()

	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "No Provider Artist"})
	require.NoError(t, err)
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "No Provider Album",
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)

	require.NoError(t, catalog.FetchMissingArtistImages(ctx, store, nil))
	require.NoError(t, catalog.FetchMissingAlbumImages(ctx, store, nil))
	require.NoError(t, catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller:    &mbz.MbzErrorCaller{},
		Artist:       "Nil Provider Listen Artist",
		TrackTitle:   "Nil Provider Track",
		ReleaseTitle: "Nil Provider Listen Album",
		Time:         time.Now(),
		UserID:       1,
	}))

	var artistSrc, albumSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artist.ID).Scan(&artistSrc))
	require.NoError(t, store.QueryRow(`SELECT image_source FROM releases WHERE id = ?`, album.ID).Scan(&albumSrc))
	require.False(t, artistSrc.Valid)
	require.False(t, albumSrc.Valid)
}
