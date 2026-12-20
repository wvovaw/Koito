package application

import "github.com/gabehf/koito/internal/application/ports"

type ImageDeps struct {
	Repository    ports.ImageRepository
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

type ImageService struct {
	Repository    ports.ImageRepository
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

func NewImageService(deps ImageDeps) *ImageService {
	return &ImageService{
		Repository:    deps.Repository,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Clock:         deps.Clock,
		TxManager:     deps.TxManager,
	}
}
