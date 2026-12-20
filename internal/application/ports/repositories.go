package ports

import (
	"context"

	"github.com/gabehf/koito/internal/db"
)

// Repository ports compose the existing db store interfaces for each
// application service. db.DB/sqlite satisfies them until T63 introduces
// narrower use-case repositories and a UnitOfWork.

type CatalogRepository interface {
	db.ArtistStore
	db.AlbumStore
	db.TrackStore
	db.TrackRedirectStore
	db.ListenStore
	PurgeAllData(ctx context.Context) error
}

type StatsRepository interface {
	db.ArtistStore
	db.AlbumStore
	db.TrackStore
	db.ListenStore
}

type AuthRepository interface {
	db.UserStore
}

type ImageRepository interface {
	db.ImageStore
	db.ArtistStore
	db.AlbumStore
}

type ImportExportRepository interface {
	db.ArtistStore
	db.AlbumStore
	db.TrackStore
	db.TrackRedirectStore
	db.ListenStore
	db.ExportStore
}
