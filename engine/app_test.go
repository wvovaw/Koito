package engine

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

type stubDB struct {
	db.DB
	ports.ReleaseDuplicateRepository
	ports.TxManager
	uow ports.UnitOfWork
}

func (s *stubDB) UnitOfWork() ports.UnitOfWork { return s.uow }

type stubUnitOfWork struct{}

func (stubUnitOfWork) WithinTx(ctx context.Context, fn func(context.Context, ports.Repositories) error) error {
	return fn(ctx, ports.Repositories{})
}

func TestBuildApplicationWiresGraph(t *testing.T) {
	uow := &stubUnitOfWork{}
	store := &stubDB{uow: uow}
	mbzc := &mbz.MbzErrorCaller{}
	provider := &images.MockFinder{}
	imageCache := imagecache.New(t.TempDir())
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)

	app := buildApplication(applicationOptions{
		store:         store,
		mbzc:          mbzc,
		imageProvider: provider,
		imageCache:    imageCache,
		cache:         cache,
	})

	require.NotNil(t, app)
	require.NotNil(t, app.Catalog)
	require.NotNil(t, app.Stats)
	require.NotNil(t, app.Analytics)
	require.NotNil(t, app.Auth)
	require.NotNil(t, app.Images)
	require.NotNil(t, app.ImportExport)

	providerAdapter := imageProviderAdapter{provider: provider}
	imageCacheAdapter := imageCacheAdapter{cache: imageCache}

	assert.Same(t, store, app.Catalog.Repository)
	assert.Same(t, mbzc, app.Catalog.MusicBrainz)
	assert.Equal(t, providerAdapter, app.Catalog.ImageProvider)
	assert.Equal(t, imageCacheAdapter, app.Catalog.ImageCache)
	assert.Same(t, cache, app.Catalog.Cache)
	assert.IsType(t, ports.SystemClock{}, app.Catalog.Clock)
	assert.Same(t, store, app.Catalog.TxManager)
	assert.Same(t, uow, app.Catalog.UnitOfWork)
	assert.NotNil(t, app.Catalog.BackfillState)
	assert.NotNil(t, app.Catalog.CandidateBackfillState)
	assert.NotSame(t, app.Catalog.BackfillState, app.Catalog.CandidateBackfillState)

	assert.Same(t, store, app.Stats.Repository)
	assert.Same(t, cache, app.Stats.Cache)
	assert.IsType(t, ports.SystemClock{}, app.Stats.Clock)

	assert.Same(t, store, app.Analytics.Repository)
	assert.Same(t, cache, app.Analytics.Cache)
	assert.IsType(t, ports.SystemClock{}, app.Analytics.Clock)
	assert.Same(t, app.Catalog.BackfillState, app.Analytics.BackfillState)

	assert.Same(t, store, app.Auth.Repository)
	assert.IsType(t, ports.SystemClock{}, app.Auth.Clock)
	assert.Same(t, store, app.Auth.TxManager)

	assert.Same(t, store, app.Images.Repository)
	assert.Equal(t, providerAdapter, app.Images.ImageProvider)
	assert.Equal(t, imageCacheAdapter, app.Images.ImageCache)
	assert.IsType(t, ports.SystemClock{}, app.Images.Clock)
	assert.Same(t, store, app.Images.TxManager)

	assert.Same(t, store, app.ImportExport.Repository)
	assert.Same(t, app.Catalog, app.ImportExport.Catalog)
	assert.Same(t, mbzc, app.ImportExport.MusicBrainz)
	assert.Equal(t, providerAdapter, app.ImportExport.ImageProvider)
	assert.Equal(t, imageCacheAdapter, app.ImportExport.ImageCache)
	assert.Same(t, cache, app.ImportExport.Cache)
	assert.IsType(t, ports.SystemClock{}, app.ImportExport.Clock)
	assert.Same(t, store, app.ImportExport.TxManager)
	assert.Same(t, uow, app.ImportExport.UnitOfWork)
	importBefore, importAfter := cfg.ImportWindow()
	assert.Equal(t, application.ImportExportConfig{
		ConfigDir:               cfg.ConfigDir(),
		ThrottleImportMs:        cfg.ThrottleImportMs(),
		ImportBefore:            importBefore,
		ImportAfter:             importAfter,
		FetchImagesDuringImport: cfg.FetchImagesDuringImport(),
		ArtistSeparators:        cfg.ArtistSeparators(),
	}, app.ImportExport.Config)
}

func TestBackfillArtistResolutionRunsWithDisabledMusicBrainz(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'GB', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(
		`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Disabled MBZ', 'Testing', true)`,
	))
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)

	app := buildApplication(applicationOptions{
		ctx:           context.Background(),
		store:         store,
		mbzc:          &mbz.MbzErrorCaller{},
		imageProvider: &images.MockFinder{},
		imageCache:    imagecache.New(t.TempDir()),
		cache:         cache,
	})

	require.NoError(t, app.Catalog.BackfillArtistResolution(context.Background()))
	assert.False(t, app.Catalog.BackfillState.Running())

	var status, source, reason string
	require.NoError(t, store.QueryRow(
		`SELECT resolution_status, country_source, resolution_reason FROM artists WHERE id = 1`,
	).Scan(&status, &source, &reason))
	assert.Equal(t, "needs_review", status)
	assert.Equal(t, "Search", source)
	assert.Equal(t, "not_found", reason)
}

type recordingProvider struct {
	artistURL  string
	artistErr  error
	albumURL   string
	albumErr   error
	shutdown   bool
	artistOpts images.ArtistImageOpts
	albumOpts  images.AlbumImageOpts
}

func (p *recordingProvider) GetArtistImage(ctx context.Context, opts images.ArtistImageOpts) (string, error) {
	p.artistOpts = opts
	return p.artistURL, p.artistErr
}

func (p *recordingProvider) GetAlbumImage(ctx context.Context, opts images.AlbumImageOpts) (string, error) {
	p.albumOpts = opts
	return p.albumURL, p.albumErr
}

func (p *recordingProvider) ValidateImageURL(ctx context.Context, url string) error {
	return images.ValidateImageURL(ctx, url)
}

func (p *recordingProvider) Shutdown() {
	p.shutdown = true
}

func TestImageProviderAdapterForwardsOptions(t *testing.T) {
	mbid := uuid.New()
	releaseGroupID := uuid.New()
	fake := &recordingProvider{
		artistURL: "https://images.example/artist.jpg",
		albumURL:  "https://images.example/album.jpg",
	}
	adapter := imageProviderAdapter{provider: fake}
	ctx := context.Background()

	require.Error(t, adapter.ValidateImageURL(ctx, "://bad"))

	url, err := adapter.GetArtistImage(ctx, ports.ArtistImageOpts{
		Aliases: []string{"Artist"},
		MBID:    &mbid,
	})
	require.NoError(t, err)
	assert.Equal(t, fake.artistURL, url)
	assert.Equal(t, []string{"Artist"}, fake.artistOpts.Aliases)
	assert.Equal(t, &mbid, fake.artistOpts.MBID)

	url, err = adapter.GetAlbumImage(ctx, ports.AlbumImageOpts{
		Artists:           []string{"Artist"},
		Album:             "Album",
		ReleaseMbzID:      &mbid,
		ReleaseGroupMbzID: &releaseGroupID,
	})
	require.NoError(t, err)
	assert.Equal(t, fake.albumURL, url)
	assert.Equal(t, []string{"Artist"}, fake.albumOpts.Artists)
	assert.Equal(t, "Album", fake.albumOpts.Album)
	assert.Equal(t, &mbid, fake.albumOpts.ReleaseMbzID)
	assert.Equal(t, &releaseGroupID, fake.albumOpts.ReleaseGroupMbzID)

	adapter.Shutdown()
	assert.True(t, fake.shutdown)
}

func TestImageProviderAdapterPropagatesErrors(t *testing.T) {
	wantArtistErr := errors.New("artist failed")
	wantAlbumErr := errors.New("album failed")
	fake := &recordingProvider{artistErr: wantArtistErr, albumErr: wantAlbumErr}
	adapter := imageProviderAdapter{provider: fake}

	_, err := adapter.GetArtistImage(context.Background(), ports.ArtistImageOpts{})
	require.ErrorIs(t, err, wantArtistErr)

	_, err = adapter.GetAlbumImage(context.Background(), ports.AlbumImageOpts{})
	require.ErrorIs(t, err, wantAlbumErr)
}

func TestImageProviderAdapterHandlesNilProvider(t *testing.T) {
	adapter := imageProviderAdapter{}

	url, err := adapter.GetArtistImage(context.Background(), ports.ArtistImageOpts{})
	require.NoError(t, err)
	assert.Empty(t, url)

	url, err = adapter.GetAlbumImage(context.Background(), ports.AlbumImageOpts{})
	require.NoError(t, err)
	assert.Empty(t, url)

	adapter.Shutdown()
}

func TestImageCacheAdapterForwardsToCache(t *testing.T) {
	cache := imagecache.New(t.TempDir())
	adapter := imageCacheAdapter{cache: cache}
	id := uuid.New()

	info, err := adapter.GetImage(id, "128x128.webp")
	require.Error(t, err)
	assert.Nil(t, info)

	require.NoError(t, adapter.DeleteImage(id))
	require.Error(t, adapter.DownloadImage(context.Background(), id, "://bad"))
	require.Error(t, adapter.SaveImage(id, strings.NewReader("")))

	assert.Equal(t, cache.Dir(), adapter.Dir())
	assert.Equal(t, cache.BuildImagePath(id, imagecache.ImageSizeSource), adapter.BuildImagePath(id, ports.ImageSizeSource))

	size, err := adapter.ParseImageSize("128x128.webp")
	require.NoError(t, err)
	assert.Equal(t, ports.ImageSizeSmall, size)
	_, err = adapter.ParseImageSize("bogus.webp")
	require.Error(t, err)

	called := false
	require.NoError(t, adapter.ForEachCachedImageID(func(uuid.UUID) { called = true }))
	assert.False(t, called)
}
