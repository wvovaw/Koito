package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
)

// ErrNotFound mirrors the repository not-found sentinel for transport callers.
var ErrNotFound = db.ErrNotFound

type CatalogDeps struct {
	Repository    ports.CatalogRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
	UnitOfWork    ports.UnitOfWork
	BackfillState *ArtistCountryBackfillState
}

type CatalogService struct {
	Repository    ports.CatalogRepository
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
	UnitOfWork    ports.UnitOfWork
	BackfillState *ArtistCountryBackfillState
}

func NewCatalogService(deps CatalogDeps) *CatalogService {
	state := deps.BackfillState
	if state == nil {
		state = NewArtistCountryBackfillState()
	}
	uow := deps.UnitOfWork
	if uow == nil {
		if provider, ok := deps.Repository.(interface{ UnitOfWork() ports.UnitOfWork }); ok {
			uow = provider.UnitOfWork()
		}
	}
	return &CatalogService{
		Repository:    deps.Repository,
		MusicBrainz:   deps.MusicBrainz,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Cache:         deps.Cache,
		Clock:         deps.Clock,
		TxManager:     deps.TxManager,
		UnitOfWork:    uow,
		BackfillState: state,
	}
}

func (s *CatalogService) invalidateStats() {
	invalidateStatsCache(s.Cache)
}

func (s *CatalogService) getArtistImage(ctx context.Context, opts ports.ArtistImageOpts) (string, error) {
	if s.ImageProvider == nil {
		return "", nil
	}
	return s.ImageProvider.GetArtistImage(ctx, opts)
}

func (s *CatalogService) getAlbumImage(ctx context.Context, opts ports.AlbumImageOpts) (string, error) {
	if s.ImageProvider == nil {
		return "", nil
	}
	return s.ImageProvider.GetAlbumImage(ctx, opts)
}

// SaveListen stores a single listen for an existing track and invalidates cached stats.
func (s *CatalogService) SaveListen(ctx context.Context, trackID int32, listenedAt time.Time, userID int32, client string) error {
	if err := s.Repository.SaveListen(ctx, db.SaveListenOpts{
		TrackID: trackID,
		Time:    listenedAt,
		UserID:  userID,
		Client:  client,
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

// UpdateArtist updates an artist's MusicBrainz ID.
func (s *CatalogService) UpdateArtist(ctx context.Context, id int32, mbid uuid.UUID) error {
	if err := s.Repository.UpdateArtist(ctx, db.UpdateArtistOpts{ID: id, MusicBrainzID: mbid}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

// UpdateAlbum updates an album's MusicBrainz ID and/or various-artists flag.
func (s *CatalogService) UpdateAlbum(ctx context.Context, id int32, mbid uuid.UUID, variousArtists *bool) error {
	opts := db.UpdateAlbumOpts{ID: id, MusicBrainzID: mbid}
	if variousArtists != nil {
		opts.VariousArtistsUpdate = true
		opts.VariousArtistsValue = *variousArtists
	}
	if err := s.Repository.UpdateAlbum(ctx, opts); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

// UpdateTrack updates a track's MusicBrainz ID.
func (s *CatalogService) UpdateTrack(ctx context.Context, id int32, mbid uuid.UUID) error {
	if err := s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{ID: id, MusicBrainzID: mbid}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}
