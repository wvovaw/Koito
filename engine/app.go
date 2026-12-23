package engine

import (
	"context"
	"io"

	"github.com/google/uuid"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

type ApplicationStore interface {
	db.DB
	ports.TxManager
	UnitOfWork() ports.UnitOfWork
}

func buildApplication(
	store ApplicationStore,
	mbzc mbz.MusicBrainzCaller,
	imageProvider images.Provider,
	imageCache *imagecache.Cache,
	cache *memkv.InMemoryStore,
) *application.App {
	return buildApplicationWithContext(context.Background(), store, mbzc, imageProvider, imageCache, cache)
}

func buildApplicationWithContext(
	ctx context.Context,
	store ApplicationStore,
	mbzc mbz.MusicBrainzCaller,
	imageProvider images.Provider,
	imageCache *imagecache.Cache,
	cache *memkv.InMemoryStore,
) *application.App {
	return buildApplicationWithClockAndContext(ctx, store, mbzc, imageProvider, imageCache, cache, ports.SystemClock{})
}

func buildApplicationWithClock(
	store ApplicationStore,
	mbzc mbz.MusicBrainzCaller,
	imageProvider images.Provider,
	imageCache *imagecache.Cache,
	cache *memkv.InMemoryStore,
	clock ports.Clock,
) *application.App {
	return buildApplicationWithClockAndContext(context.Background(), store, mbzc, imageProvider, imageCache, cache, clock)
}

func buildApplicationWithClockAndContext(
	ctx context.Context,
	store ApplicationStore,
	mbzc mbz.MusicBrainzCaller,
	imageProvider images.Provider,
	imageCache *imagecache.Cache,
	cache *memkv.InMemoryStore,
	clock ports.Clock,
) *application.App {
	if clock == nil {
		clock = ports.SystemClock{}
	}
	txManager := ports.TxManager(store)
	uow := store.UnitOfWork()
	provider := imageProviderAdapter{provider: imageProvider}
	imageCachePort := imageCacheAdapter{cache: imageCache}
	backfillState := application.NewArtistCountryBackfillState()
	importBefore, importAfter := cfg.ImportWindow()

	return application.New(application.AppDeps{
		Catalog: application.CatalogDeps{
			Repository:    store,
			MusicBrainz:   mbzc,
			ImageProvider: provider,
			ImageCache:    imageCachePort,
			Cache:         cache,
			Clock:         clock,
			TxManager:     txManager,
			UnitOfWork:    uow,
			BackfillState: backfillState,
			Lifecycle:     ctx,
		},
		Stats: application.StatsDeps{
			Repository: store,
			Cache:      cache,
			Clock:      clock,
		},
		Analytics: application.AnalyticsDeps{
			Repository:    store,
			Cache:         cache,
			Clock:         clock,
			BackfillState: backfillState,
		},
		Auth: application.AuthDeps{
			Repository: store,
			Clock:      clock,
			TxManager:  txManager,
		},
		Images: application.ImageDeps{
			Repository:    store,
			ImageProvider: provider,
			ImageCache:    imageCachePort,
			Clock:         clock,
			TxManager:     txManager,
		},
		ImportExport: application.ImportExportDeps{
			Repository: store,
			Config: application.ImportExportConfig{
				ConfigDir:               cfg.ConfigDir(),
				ThrottleImportMs:        cfg.ThrottleImportMs(),
				ImportBefore:            importBefore,
				ImportAfter:             importAfter,
				FetchImagesDuringImport: cfg.FetchImagesDuringImport(),
				ArtistSeparators:        cfg.ArtistSeparators(),
			},
			MusicBrainz:   mbzc,
			ImageProvider: provider,
			ImageCache:    imageCachePort,
			Cache:         cache,
			Clock:         clock,
			TxManager:     txManager,
			UnitOfWork:    uow,
		},
	})
}

type imageProviderAdapter struct {
	provider images.Provider
}

func (a imageProviderAdapter) GetArtistImage(ctx context.Context, opts ports.ArtistImageOpts) (string, error) {
	if a.provider == nil {
		return "", nil
	}
	return a.provider.GetArtistImage(ctx, images.ArtistImageOpts{
		Aliases: opts.Aliases,
		MBID:    opts.MBID,
	})
}

func (a imageProviderAdapter) GetAlbumImage(ctx context.Context, opts ports.AlbumImageOpts) (string, error) {
	if a.provider == nil {
		return "", nil
	}
	return a.provider.GetAlbumImage(ctx, images.AlbumImageOpts{
		Artists:           opts.Artists,
		Album:             opts.Album,
		ReleaseMbzID:      opts.ReleaseMbzID,
		ReleaseGroupMbzID: opts.ReleaseGroupMbzID,
	})
}

func (a imageProviderAdapter) ValidateImageURL(ctx context.Context, url string) error {
	if a.provider == nil {
		return nil
	}
	return a.provider.ValidateImageURL(ctx, url)
}

func (a imageProviderAdapter) Shutdown() {
	if a.provider != nil {
		a.provider.Shutdown()
	}
}

type imageCacheAdapter struct {
	cache *imagecache.Cache
}

func (a imageCacheAdapter) DownloadImage(ctx context.Context, imgid uuid.UUID, url string) error {
	return a.cache.DownloadImage(ctx, imgid, url)
}

func (a imageCacheAdapter) SaveImage(imgid uuid.UUID, image io.Reader) error {
	return a.cache.SaveImage(imgid, image)
}

func (a imageCacheAdapter) GetImage(imgid uuid.UUID, image string) (*ports.ImageInfo, error) {
	info, err := a.cache.GetImage(imgid, image)
	if err != nil {
		return nil, err
	}
	return &ports.ImageInfo{
		Path: info.Path,
		Mime: info.Mime,
	}, nil
}

func (a imageCacheAdapter) DeleteImage(imgid uuid.UUID) error {
	return a.cache.DeleteImage(imgid)
}

func (a imageCacheAdapter) Dir() string {
	return a.cache.Dir()
}

func (a imageCacheAdapter) BuildImagePath(imageid uuid.UUID, size ports.ImageSize) string {
	return a.cache.BuildImagePath(imageid, imagecache.ImageSize(size))
}

func (a imageCacheAdapter) ForEachCachedImageID(foreach func(imageID uuid.UUID)) error {
	return a.cache.ForEachCachedImageID(foreach)
}

func (a imageCacheAdapter) ParseImageSize(s string) (ports.ImageSize, error) {
	size, err := imagecache.ParseImageSize(s)
	if err != nil {
		return "", err
	}
	return ports.ImageSize(size), nil
}
