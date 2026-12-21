package handlers_test

import (
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
)

func newTestCatalogService(repo ports.CatalogRepository, cache ports.Cache) *application.CatalogService {
	ensureTestConfigLoaded()
	return application.NewCatalogService(application.CatalogDeps{
		Repository: repo,
		Cache:      cache,
	})
}

func newTestStatsService(repo ports.StatsRepository, cache ports.Cache) *application.StatsService {
	ensureTestConfigLoaded()
	return application.NewStatsService(application.StatsDeps{
		Repository: repo,
		Cache:      cache,
	})
}

func newTestAnalyticsService(repo ports.StatsRepository, cache ports.Cache, state *application.ArtistCountryBackfillState) *application.AnalyticsService {
	ensureTestConfigLoaded()
	return application.NewAnalyticsService(application.AnalyticsDeps{
		Repository:    repo,
		Cache:         cache,
		BackfillState: state,
	})
}
