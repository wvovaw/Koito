package application

import (
	"context"

	"github.com/gabehf/koito/internal/db"
)

type AlbumMergeSelection = db.AlbumMergeSelection

type AlbumMergeSummary = db.AlbumMergeResult

type MergeArtistsResult = db.ArtistMergeResult

func (s *CatalogService) MergeAlbumsWithResult(ctx context.Context, fromID, toID int32, replaceImage bool) (*AlbumMergeSummary, error) {
	if err := validateMergePreviewIDs("album", fromID, toID); err != nil {
		return nil, err
	}
	var result db.AlbumMergeResult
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

func (s *CatalogService) MergeArtistsWithAlbumMerges(ctx context.Context, fromID, toID int32, replaceImage, transferMbid bool, selections []AlbumMergeSelection) (*MergeArtistsResult, error) {
	if err := validateMergePreviewIDs("artist", fromID, toID); err != nil {
		return nil, err
	}
	if err := db.ValidateAlbumMergeSelections(selections); err != nil {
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
