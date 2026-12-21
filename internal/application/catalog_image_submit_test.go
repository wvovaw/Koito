package application_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
)

type fakePortImageProvider struct {
	artistURL      string
	albumURL       string
	artistErr      error
	albumErr       error
	artistCalls    int
	albumCalls     int
	lastArtistOpts ports.ArtistImageOpts
	lastAlbumOpts  ports.AlbumImageOpts
}

func (f *fakePortImageProvider) GetArtistImage(ctx context.Context, opts ports.ArtistImageOpts) (string, error) {
	f.artistCalls++
	f.lastArtistOpts = opts
	return f.artistURL, f.artistErr
}

func (f *fakePortImageProvider) GetAlbumImage(ctx context.Context, opts ports.AlbumImageOpts) (string, error) {
	f.albumCalls++
	f.lastAlbumOpts = opts
	return f.albumURL, f.albumErr
}

func (f *fakePortImageProvider) ValidateImageURL(context.Context, string) error { return nil }

func (f *fakePortImageProvider) Shutdown() {}

func TestSubmitListenUsesInjectedImageProvider(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()
	provider := &fakePortImageProvider{
		artistURL: "https://images.example/artist.jpg",
		albumURL:  "https://images.example/album.jpg",
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   &mbz.MbzErrorCaller{},
		ImageProvider: provider,
	})

	err := svc.SubmitListen(ctx, application.SubmitListenOpts{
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
	provider := &fakePortImageProvider{
		artistErr: errors.New("artist provider failed"),
		albumErr:  errors.New("album provider failed"),
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   &mbz.MbzErrorCaller{},
		ImageProvider: provider,
	})

	err := svc.SubmitListen(ctx, application.SubmitListenOpts{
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
	provider := &fakePortImageProvider{artistURL: "https://images.example/associate.jpg"}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   &mbz.MbzErrorCaller{},
		ImageProvider: provider,
	})

	artists, err := svc.AssociateArtists(ctx, application.AssociateArtistsOpts{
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

func TestSubmitListenNilImageProviderIsSafe(t *testing.T) {
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, newTestCatalogService(store, &mbz.MbzErrorCaller{}, nil).SubmitListen(ctx, application.SubmitListenOpts{
		Artist:       "Nil Provider Listen Artist",
		TrackTitle:   "Nil Provider Track",
		ReleaseTitle: "Nil Provider Listen Album",
		Time:         time.Now(),
		UserID:       1,
	}))

	artist, err := store.GetArtist(ctx, db.GetArtistOpts{Name: "Nil Provider Listen Artist"})
	require.NoError(t, err)
	var artistSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artist.ID).Scan(&artistSrc))
	require.False(t, artistSrc.Valid)
}
