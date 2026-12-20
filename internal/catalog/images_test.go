package catalog_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
)

func newTestDB() *sqlite.Sqlite {
	s, err := sqlite.NewInMemory()
	if err != nil {
		panic(err)
	}
	if err := s.Exec(`INSERT INTO users (username, password) VALUES ('test', 0x123)`); err != nil {
		panic(err)
	}
	return s
}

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

	var artistSrc, albumSrc sql.NullString
	require.NoError(t, store.QueryRow(`SELECT image_source FROM artists WHERE id = ?`, artist.ID).Scan(&artistSrc))
	require.NoError(t, store.QueryRow(`SELECT image_source FROM releases WHERE id = ?`, album.ID).Scan(&albumSrc))
	require.False(t, artistSrc.Valid)
	require.False(t, albumSrc.Valid)
}
