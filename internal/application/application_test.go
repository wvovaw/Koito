package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
)

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	return f.now
}

type fakeTxManager struct {
	calls int
}

func (f *fakeTxManager) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(ctx)
}

type stubCatalogRepo struct{ ports.CatalogRepository }
type stubStatsRepo struct{ ports.StatsRepository }
type stubAnalyticsRepo struct{ ports.StatsRepository }
type stubAuthRepo struct{ ports.AuthRepository }
type stubImageRepo struct{ ports.ImageRepository }
type stubImportExportRepo struct{ ports.ImportExportRepository }
type stubMusicBrainz struct{ ports.MusicBrainzCaller }
type stubImageProvider struct{ ports.ImageProvider }
type stubImageCache struct{ ports.ImageCache }
type stubCache struct{ ports.Cache }

type stubListenSubmitter struct{}

func (stubListenSubmitter) SubmitListen(context.Context, application.SubmitListenOpts) error {
	return nil
}

func TestNewCatalogServiceStoresDeps(t *testing.T) {
	repo := &stubCatalogRepo{}
	mbz := &stubMusicBrainz{}
	provider := &stubImageProvider{}
	imageCache := &stubImageCache{}
	cache := &stubCache{}
	clock := fakeClock{now: time.Unix(123, 0).UTC()}
	tx := &fakeTxManager{}

	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		MusicBrainz:   mbz,
		ImageProvider: provider,
		ImageCache:    imageCache,
		Cache:         cache,
		Clock:         clock,
		TxManager:     tx,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, mbz, svc.MusicBrainz)
	assert.Equal(t, provider, svc.ImageProvider)
	assert.Equal(t, imageCache, svc.ImageCache)
	assert.Equal(t, cache, svc.Cache)
	assert.Equal(t, clock, svc.Clock)
	assert.Equal(t, time.Unix(123, 0).UTC(), svc.Clock.Now())
	assert.Equal(t, tx, svc.TxManager)
	assert.NotNil(t, svc.BackfillState)
	assert.NotNil(t, svc.CandidateBackfillState)
	assert.NotSame(t, svc.BackfillState, svc.CandidateBackfillState)

	customState := application.NewArtistResolutionBackfillState()
	customCandidateState := application.NewArtistResolutionBackfillState()
	svcWithState := application.NewCatalogService(application.CatalogDeps{
		Repository:             repo,
		BackfillState:          customState,
		CandidateBackfillState: customCandidateState,
	})
	assert.Same(t, customState, svcWithState.BackfillState)
	assert.Same(t, customCandidateState, svcWithState.CandidateBackfillState)

	called := false
	require.NoError(t, svc.TxManager.WithinTx(context.Background(), func(context.Context) error {
		called = true
		return nil
	}))
	assert.True(t, called)
	assert.Equal(t, 1, tx.calls)
}

func TestNewStatsServiceStoresDeps(t *testing.T) {
	repo := &stubStatsRepo{}
	cache := &stubCache{}
	clock := fakeClock{now: time.Unix(456, 0).UTC()}

	svc := application.NewStatsService(application.StatsDeps{
		Repository: repo,
		Cache:      cache,
		Clock:      clock,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, cache, svc.Cache)
	assert.Equal(t, clock, svc.Clock)
}

func TestNewAnalyticsServiceStoresDeps(t *testing.T) {
	repo := &stubAnalyticsRepo{}
	cache := &stubCache{}
	clock := fakeClock{now: time.Unix(567, 0).UTC()}
	state := application.NewArtistResolutionBackfillState()

	svc := application.NewAnalyticsService(application.AnalyticsDeps{
		Repository:    repo,
		Cache:         cache,
		Clock:         clock,
		BackfillState: state,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, cache, svc.Cache)
	assert.Equal(t, clock, svc.Clock)
	assert.Same(t, state, svc.BackfillState)

	withDefaultState := application.NewAnalyticsService(application.AnalyticsDeps{Repository: repo})
	assert.NotNil(t, withDefaultState.BackfillState)
}

func TestNewAuthServiceStoresDeps(t *testing.T) {
	repo := &stubAuthRepo{}
	clock := fakeClock{now: time.Unix(789, 0).UTC()}
	tx := &fakeTxManager{}

	svc := application.NewAuthService(application.AuthDeps{
		Repository: repo,
		Clock:      clock,
		TxManager:  tx,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, clock, svc.Clock)
	assert.Equal(t, tx, svc.TxManager)

	withDefaultClock := application.NewAuthService(application.AuthDeps{Repository: repo})
	assert.IsType(t, ports.SystemClock{}, withDefaultClock.Clock)
}

func TestNewImageServiceStoresDeps(t *testing.T) {
	repo := &stubImageRepo{}
	provider := &stubImageProvider{}
	imageCache := &stubImageCache{}
	clock := fakeClock{now: time.Unix(101, 0).UTC()}
	tx := &fakeTxManager{}

	svc := application.NewImageService(application.ImageDeps{
		Repository:    repo,
		ImageProvider: provider,
		ImageCache:    imageCache,
		Clock:         clock,
		TxManager:     tx,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, provider, svc.ImageProvider)
	assert.Equal(t, imageCache, svc.ImageCache)
	assert.Equal(t, clock, svc.Clock)
	assert.Equal(t, tx, svc.TxManager)
}

func TestNewImportExportServiceStoresDeps(t *testing.T) {
	repo := &stubImportExportRepo{}
	submitter := stubListenSubmitter{}
	config := application.ImportExportConfig{
		ConfigDir:        "/tmp/config",
		ThrottleImportMs: 25,
	}
	mbz := &stubMusicBrainz{}
	provider := &stubImageProvider{}
	imageCache := &stubImageCache{}
	cache := &stubCache{}
	clock := fakeClock{now: time.Unix(202, 0).UTC()}
	tx := &fakeTxManager{}

	svc := application.NewImportExportService(application.ImportExportDeps{
		Repository:    repo,
		Catalog:       submitter,
		Config:        config,
		MusicBrainz:   mbz,
		ImageProvider: provider,
		ImageCache:    imageCache,
		Cache:         cache,
		Clock:         clock,
		TxManager:     tx,
	})

	require.NotNil(t, svc)
	assert.Equal(t, repo, svc.Repository)
	assert.Equal(t, submitter, svc.Catalog)
	assert.Equal(t, config, svc.Config)
	assert.Equal(t, mbz, svc.MusicBrainz)
	assert.Equal(t, provider, svc.ImageProvider)
	assert.Equal(t, imageCache, svc.ImageCache)
	assert.Equal(t, cache, svc.Cache)
	assert.Equal(t, clock, svc.Clock)
	assert.Equal(t, tx, svc.TxManager)
}

func TestNewAppWiresServices(t *testing.T) {
	clock := fakeClock{now: time.Unix(303, 0).UTC()}
	tx := &fakeTxManager{}
	catalogRepo := &stubCatalogRepo{}
	statsRepo := &stubStatsRepo{}
	analyticsRepo := &stubAnalyticsRepo{}
	authRepo := &stubAuthRepo{}
	imageRepo := &stubImageRepo{}
	importExportRepo := &stubImportExportRepo{}
	mbz := &stubMusicBrainz{}
	provider := &stubImageProvider{}
	imageCache := &stubImageCache{}
	cache := &stubCache{}

	app := application.New(application.AppDeps{
		Catalog: application.CatalogDeps{
			Repository:    catalogRepo,
			MusicBrainz:   mbz,
			ImageProvider: provider,
			ImageCache:    imageCache,
			Cache:         cache,
			Clock:         clock,
			TxManager:     tx,
		},
		Stats: application.StatsDeps{
			Repository: statsRepo,
			Cache:      cache,
			Clock:      clock,
		},
		Analytics: application.AnalyticsDeps{
			Repository: analyticsRepo,
			Cache:      cache,
			Clock:      clock,
		},
		Auth: application.AuthDeps{
			Repository: authRepo,
			Clock:      clock,
			TxManager:  tx,
		},
		Images: application.ImageDeps{
			Repository:    imageRepo,
			ImageProvider: provider,
			ImageCache:    imageCache,
			Clock:         clock,
			TxManager:     tx,
		},
		ImportExport: application.ImportExportDeps{
			Repository:    importExportRepo,
			MusicBrainz:   mbz,
			ImageProvider: provider,
			ImageCache:    imageCache,
			Cache:         cache,
			Clock:         clock,
			TxManager:     tx,
		},
	})

	require.NotNil(t, app)
	require.NotNil(t, app.Catalog)
	require.NotNil(t, app.Stats)
	require.NotNil(t, app.Analytics)
	require.NotNil(t, app.Auth)
	require.NotNil(t, app.Images)
	require.NotNil(t, app.ImportExport)
	assert.Equal(t, catalogRepo, app.Catalog.Repository)
	assert.Equal(t, statsRepo, app.Stats.Repository)
	assert.Equal(t, analyticsRepo, app.Analytics.Repository)
	assert.Equal(t, authRepo, app.Auth.Repository)
	assert.Equal(t, imageRepo, app.Images.Repository)
	assert.Equal(t, importExportRepo, app.ImportExport.Repository)
	assert.Same(t, app.Catalog, app.ImportExport.Catalog)
	assert.Equal(t, mbz, app.Catalog.MusicBrainz)
	assert.Equal(t, provider, app.Catalog.ImageProvider)
	assert.Equal(t, imageCache, app.Catalog.ImageCache)
	assert.Equal(t, cache, app.Stats.Cache)
	assert.Equal(t, clock, app.Stats.Clock)
	assert.Equal(t, cache, app.Analytics.Cache)
	assert.Equal(t, clock, app.Analytics.Clock)
}
