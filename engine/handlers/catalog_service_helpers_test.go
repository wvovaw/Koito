package handlers_test

import (
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
)

func newTestCatalogService(repo ports.CatalogRepository, cache ports.Cache) *application.CatalogService {
	return application.NewCatalogService(application.CatalogDeps{
		Repository: repo,
		Cache:      cache,
	})
}
