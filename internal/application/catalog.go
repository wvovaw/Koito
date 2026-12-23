package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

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
	Lifecycle     context.Context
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
	Lifecycle     context.Context
}

func NewCatalogService(deps CatalogDeps) *CatalogService {
	state := deps.BackfillState
	if state == nil {
		state = NewArtistCountryBackfillState()
	}
	lifecycle := deps.Lifecycle
	if lifecycle == nil {
		lifecycle = context.Background()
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
		Lifecycle:     lifecycle,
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

func (s *CatalogService) UpdateArtist(ctx context.Context, id int32, mbid uuid.UUID) error {
	opts := db.UpdateArtistOpts{ID: id, MusicBrainzID: mbid}
	triggerBackfill := false
	if s.MusicBrainz == nil {
		opts.ResolutionStatus = models.ArtistResolutionPending
	} else {
		mbzArtist, err := s.MusicBrainz.GetArtist(ctx, mbid)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if isMusicBrainzArtistNotFound(err) {
				return fmt.Errorf("%w: %w", ErrMusicBrainzArtistNotFound, err)
			}
			opts.ResolutionStatus = models.ArtistResolutionPending
			triggerBackfill = true
		} else if mbzArtist == nil {
			opts.ResolutionStatus = models.ArtistResolutionPending
			triggerBackfill = true
		} else {
			country := mbzArtist.CountryCode()
			if country == "" {
				reason := models.ArtistResolutionReasonNoCountry
				opts.ResolutionStatus = models.ArtistResolutionNeedsReview
				opts.ResolutionReason = &reason
			} else {
				opts.Country = country
				opts.CountrySource = db.InformationSourceMusicBrainz
				opts.ResolutionStatus = models.ArtistResolutionResolved
			}
		}
	}
	if err := s.Repository.UpdateArtist(ctx, opts); err != nil {
		return err
	}
	s.invalidateStats()
	if triggerBackfill {
		s.triggerArtistResolutionBackfill()
	}
	return nil
}

func isMusicBrainzArtistNotFound(err error) bool {
	var httpErr *ports.MusicBrainzHTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	return httpErr.StatusCode == http.StatusNotFound || httpErr.StatusCode == http.StatusBadRequest
}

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

func (s *CatalogService) UpdateTrack(ctx context.Context, id int32, mbid uuid.UUID) error {
	if err := s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{ID: id, MusicBrainzID: mbid}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}
