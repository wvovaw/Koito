package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type CatalogDeps struct {
	Repository             ports.CatalogRepository
	MusicBrainz            ports.MusicBrainzCaller
	ImageProvider          ports.ImageProvider
	ImageCache             ports.ImageCache
	Cache                  ports.Cache
	Clock                  ports.Clock
	TxManager              ports.TxManager
	UnitOfWork             ports.UnitOfWork
	BackfillState          *ArtistResolutionBackfillState
	CandidateBackfillState *ArtistResolutionBackfillState
	Lifecycle              context.Context
}

type CatalogService struct {
	Repository             ports.CatalogRepository
	MusicBrainz            ports.MusicBrainzCaller
	ImageProvider          ports.ImageProvider
	ImageCache             ports.ImageCache
	Cache                  ports.Cache
	Clock                  ports.Clock
	TxManager              ports.TxManager
	UnitOfWork             ports.UnitOfWork
	BackfillState          *ArtistResolutionBackfillState
	CandidateBackfillState *ArtistResolutionBackfillState
	Lifecycle              context.Context
}

func NewCatalogService(deps CatalogDeps) *CatalogService {
	state := deps.BackfillState
	if state == nil {
		state = NewArtistResolutionBackfillState()
	}
	candidateState := deps.CandidateBackfillState
	if candidateState == nil {
		candidateState = NewArtistResolutionBackfillState()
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
		Repository:             deps.Repository,
		MusicBrainz:            deps.MusicBrainz,
		ImageProvider:          deps.ImageProvider,
		ImageCache:             deps.ImageCache,
		Cache:                  deps.Cache,
		Clock:                  deps.Clock,
		TxManager:              deps.TxManager,
		UnitOfWork:             uow,
		BackfillState:          state,
		CandidateBackfillState: candidateState,
		Lifecycle:              lifecycle,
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
	var opts db.UpdateArtistOpts
	triggerBackfill := false
	if s.MusicBrainz == nil {
		opts = artistPendingUpdate(id, mbid)
	} else {
		mbzArtist, err := s.MusicBrainz.GetArtist(ctx, mbid)
		switch {
		case err != nil:
			switch classifyMusicBrainzError(ctx, err) {
			case musicBrainzErrorCanceled:
				return ctx.Err()
			case musicBrainzErrorNotFound:
				return fmt.Errorf("%w: %w", ErrMusicBrainzArtistNotFound, err)
			case musicBrainzErrorTransient:
				opts = artistPendingUpdate(id, mbid)
				triggerBackfill = true
			default:
				opts = artistReviewUpdate(id, mbid, models.ArtistResolutionReasonNotFound)
			}
		case mbzArtist == nil:
			opts = artistPendingUpdate(id, mbid)
			triggerBackfill = true
		default:
			opts = artistResolutionUpdate(id, mbid, mbzArtist.CountryCode(), db.InformationSourceMusicBrainz)
		}
	}
	if err := s.Repository.UpdateArtist(ctx, opts); err != nil {
		if errors.Is(err, ErrConflict) {
			if owner, lookupErr := s.Repository.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: mbid}); lookupErr == nil && owner != nil {
				return &ArtistMbidConflictError{Artist: owner}
			}
		}
		return err
	}
	s.invalidateStats()
	if triggerBackfill {
		s.triggerArtistResolutionBackfill()
	}
	return nil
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
