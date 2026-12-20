// Package application holds Koito use-case services and depends only on ports.
package application

// App groups the application services built in the composition root.
type App struct {
	Catalog      *CatalogService
	Stats        *StatsService
	Auth         *AuthService
	Images       *ImageService
	ImportExport *ImportExportService
}

type AppDeps struct {
	Catalog      CatalogDeps
	Stats        StatsDeps
	Auth         AuthDeps
	Images       ImageDeps
	ImportExport ImportExportDeps
}

func New(deps AppDeps) *App {
	return &App{
		Catalog:      NewCatalogService(deps.Catalog),
		Stats:        NewStatsService(deps.Stats),
		Auth:         NewAuthService(deps.Auth),
		Images:       NewImageService(deps.Images),
		ImportExport: NewImportExportService(deps.ImportExport),
	}
}
