package application

import "github.com/gabehf/koito/internal/application/ports"

type ImportExportDeps struct {
	Repository    ports.ImportExportRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

type ImportExportService struct {
	Repository    ports.ImportExportRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

func NewImportExportService(deps ImportExportDeps) *ImportExportService {
	return &ImportExportService{
		Repository:    deps.Repository,
		MusicBrainz:   deps.MusicBrainz,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Cache:         deps.Cache,
		Clock:         deps.Clock,
		TxManager:     deps.TxManager,
	}
}
