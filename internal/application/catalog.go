package application

import "github.com/gabehf/koito/internal/application/ports"

type CatalogDeps struct {
	Repository    ports.CatalogRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

type CatalogService struct {
	Repository    ports.CatalogRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

func NewCatalogService(deps CatalogDeps) *CatalogService {
	return &CatalogService{
		Repository:    deps.Repository,
		MusicBrainz:   deps.MusicBrainz,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Cache:         deps.Cache,
		Clock:         deps.Clock,
		TxManager:     deps.TxManager,
	}
}
