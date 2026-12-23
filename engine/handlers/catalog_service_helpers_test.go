package handlers_test

import (
	"context"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
)

func newTestCatalogService(repo ports.CatalogRepository, cache ports.Cache) *application.CatalogService {
	return newTestCatalogServiceWithMBZ(repo, cache, nil)
}

func newTestCatalogServiceWithMBZ(repo ports.CatalogRepository, cache ports.Cache, mbzc ports.MusicBrainzCaller) *application.CatalogService {
	ensureTestConfigLoaded()
	return application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: mbzc,
		Cache:       cache,
	})
}

func newTestCatalogServiceWithLifecycle(
	repo ports.CatalogRepository,
	mbzc ports.MusicBrainzCaller,
	state *application.ArtistResolutionBackfillState,
	lifecycle context.Context,
) *application.CatalogService {
	ensureTestConfigLoaded()
	return application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		MusicBrainz:   mbzc,
		BackfillState: state,
		Lifecycle:     lifecycle,
	})
}

func newTestStatsService(repo ports.StatsRepository, cache ports.Cache) *application.StatsService {
	ensureTestConfigLoaded()
	return application.NewStatsService(application.StatsDeps{
		Repository: repo,
		Cache:      cache,
	})
}

func newTestAnalyticsService(repo ports.StatsRepository, cache ports.Cache, state *application.ArtistResolutionBackfillState) *application.AnalyticsService {
	ensureTestConfigLoaded()
	return application.NewAnalyticsService(application.AnalyticsDeps{
		Repository:    repo,
		Cache:         cache,
		BackfillState: state,
	})
}
