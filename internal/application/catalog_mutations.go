package application

import (
	"context"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func (s *CatalogService) MergeArtists(ctx context.Context, fromID, toID int32, replaceImage, transferMbid bool) error {
	if fromID == toID {
		return fmt.Errorf("%w: source and target artists must differ", ErrInvalidInput)
	}
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.MergeArtists(ctx, fromID, toID, replaceImage, transferMbid)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) MergeAlbums(ctx context.Context, fromID, toID int32, replaceImage bool) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.MergeAlbums(ctx, fromID, toID, replaceImage)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) MergeTracks(ctx context.Context, fromID, toID int32, createRedirect bool) (int64, error) {
	var conflicts int64
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		var err error
		conflicts, err = s.Repository.MergeTracks(ctx, fromID, toID, createRedirect)
		return err
	}); err != nil {
		return 0, err
	}
	s.invalidateStats()
	return conflicts, nil
}

func (s *CatalogService) SwapTrackTitleArtist(ctx context.Context, id int32, clearMBID bool) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{
			ID:        id,
			ClearMBID: clearMBID,
		})
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteListen(ctx context.Context, userID, trackID int32, listenedAt time.Time) error {
	if err := s.Repository.DeleteListen(ctx, userID, trackID, listenedAt); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteListenByID(ctx context.Context, userID, id int32) error {
	if err := s.Repository.DeleteListenByID(ctx, userID, id); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) PurgeAllData(ctx context.Context) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.PurgeAllData(ctx)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteArtist(ctx context.Context, id int32) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.DeleteArtist(ctx, id)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteArtistAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.DeleteArtistAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteAlbum(ctx context.Context, id int32) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.DeleteAlbum(ctx, id)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteAlbumAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.DeleteAlbumAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteTrack(ctx context.Context, id int32) error {
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.Repository.DeleteTrack(ctx, id)
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteTrackAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.DeleteTrackAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteTrackArtist(ctx context.Context, trackID, artistID int32) error {
	if err := s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:            trackID,
		RemoveArtists: []int32{artistID},
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) CreateArtistAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SaveArtistAliases(ctx, id, []string{alias}, "Manual"); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) CreateAlbumAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SaveAlbumAliases(ctx, id, []string{alias}, "Manual"); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) CreateTrackAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SaveTrackAliases(ctx, id, []string{alias}, "Manual"); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) AddTrackArtists(ctx context.Context, trackID int32, artistIDs []int32) error {
	if err := s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:         trackID,
		AddArtists: artistIDs,
	}); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) SetPrimaryArtistAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SetPrimaryArtistAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) SetPrimaryAlbumAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SetPrimaryAlbumAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) SetPrimaryTrackAlias(ctx context.Context, id int32, alias string) error {
	if err := s.Repository.SetPrimaryTrackAlias(ctx, id, alias); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) SetPrimaryAlbumArtist(ctx context.Context, albumID, artistID int32, isPrimary bool) error {
	if err := s.Repository.SetPrimaryAlbumArtist(ctx, albumID, artistID, isPrimary); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) SetPrimaryTrackArtist(ctx context.Context, trackID, artistID int32, isPrimary bool) error {
	if err := s.Repository.SetPrimaryTrackArtist(ctx, trackID, artistID, isPrimary); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) ListTrackRedirects(ctx context.Context) ([]*models.TrackRedirect, error) {
	return s.Repository.ListTrackRedirects(ctx)
}

func (s *CatalogService) SetTrackRedirectEnabled(ctx context.Context, id int32, enabled bool) error {
	if err := s.Repository.SetTrackRedirectEnabled(ctx, id, enabled); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}

func (s *CatalogService) DeleteTrackRedirect(ctx context.Context, id int32) error {
	if err := s.Repository.DeleteTrackRedirect(ctx, id); err != nil {
		return err
	}
	s.invalidateStats()
	return nil
}
