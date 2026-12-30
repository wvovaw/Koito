package application

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

type ReleaseMergeSelection = db.AlbumMergeSelection

type ReleaseMergeSummary = db.ReleaseMergeResult

type MergeArtistsResult = db.ArtistMergeResult

func validateReleaseMergeSelections(selections []ReleaseMergeSelection) error {
	used := make(map[int32]struct{})
	for _, selection := range selections {
		if selection.TargetAlbumID <= 0 {
			return fmt.Errorf("%w: target album id must be positive", ErrInvalidInput)
		}
		if len(selection.AlbumIDs) < 2 {
			return fmt.Errorf("%w: release merge requires at least two albums", ErrInvalidInput)
		}
		seen := make(map[int32]struct{}, len(selection.AlbumIDs))
		hasTarget := false
		for _, id := range selection.AlbumIDs {
			if id <= 0 {
				return fmt.Errorf("%w: album id must be positive", ErrInvalidInput)
			}
			if _, ok := seen[id]; ok {
				return fmt.Errorf("%w: duplicate album in release merge selection", ErrInvalidInput)
			}
			seen[id] = struct{}{}
			if _, ok := used[id]; ok {
				return fmt.Errorf("%w: album selected in multiple release merges", ErrInvalidInput)
			}
			used[id] = struct{}{}
			if id == selection.TargetAlbumID {
				hasTarget = true
			}
		}
		if !hasTarget {
			return fmt.Errorf("%w: target album must be part of release merge selection", ErrInvalidInput)
		}
	}
	return nil
}

func (s *CatalogService) MergeAlbumsWithResult(ctx context.Context, fromID, toID int32, replaceImage bool) (*ReleaseMergeSummary, error) {
	if fromID == toID {
		return nil, fmt.Errorf("%w: source and target albums must differ", ErrInvalidInput)
	}
	var result db.ReleaseMergeResult
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		var err error
		result, err = s.Repository.MergeAlbumsWithResult(ctx, fromID, toID, replaceImage)
		return err
	}); err != nil {
		return nil, err
	}
	s.invalidateStats()
	return &result, nil
}

func (s *CatalogService) MergeArtistsWithAlbumMerges(ctx context.Context, fromID, toID int32, replaceImage, transferMbid bool, selections []ReleaseMergeSelection) (*MergeArtistsResult, error) {
	if fromID == toID {
		return nil, fmt.Errorf("%w: source and target artists must differ", ErrInvalidInput)
	}
	if err := validateReleaseMergeSelections(selections); err != nil {
		return nil, err
	}
	var result db.ArtistMergeResult
	if err := withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		var err error
		result, err = s.Repository.MergeArtistsWithAlbumMerges(ctx, fromID, toID, replaceImage, transferMbid, selections)
		return err
	}); err != nil {
		return nil, err
	}
	s.invalidateStats()
	return &result, nil
}
