// Package application holds Koito use-case services and depends only on ports.
package application

import (
	"context"

	"github.com/gabehf/koito/internal/application/ports"
)

// withinTx runs fn inside a UnitOfWork transaction when available. Repository
// calls must receive the callback context so they execute on the active
// transaction instead of the connection pool.
func withinTx(ctx context.Context, uow ports.UnitOfWork, tx ports.TxManager, fn func(context.Context) error) error {
	if uow != nil {
		return uow.WithinTx(ctx, func(txCtx context.Context, _ ports.Repositories) error {
			return fn(txCtx)
		})
	}
	if tx != nil {
		return tx.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

// App groups the application services built in the composition root.
type App struct {
	Catalog      *CatalogService
	Stats        *StatsService
	Analytics    *AnalyticsService
	Auth         *AuthService
	Images       *ImageService
	ImportExport *ImportExportService
}

type AppDeps struct {
	Catalog      CatalogDeps
	Stats        StatsDeps
	Analytics    AnalyticsDeps
	Auth         AuthDeps
	Images       ImageDeps
	ImportExport ImportExportDeps
}

func New(deps AppDeps) *App {
	catalog := NewCatalogService(deps.Catalog)
	importExportDeps := deps.ImportExport
	if importExportDeps.Catalog == nil {
		importExportDeps.Catalog = catalog
	}
	return &App{
		Catalog:      catalog,
		Stats:        NewStatsService(deps.Stats),
		Analytics:    NewAnalyticsService(deps.Analytics),
		Auth:         NewAuthService(deps.Auth),
		Images:       NewImageService(deps.Images),
		ImportExport: NewImportExportService(importExportDeps),
	}
}
