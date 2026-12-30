package application

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/db"
)

func validateMergePreviewIDs(kind string, sourceID, targetID int32) error {
	if sourceID <= 0 || targetID <= 0 {
		return fmt.Errorf("%w: %s ids must be positive", ErrInvalidInput, kind)
	}
	if sourceID == targetID {
		return fmt.Errorf("%w: source and target %ss must differ", ErrInvalidInput, kind)
	}
	return nil
}

func (s *CatalogService) PreviewArtistMerge(ctx context.Context, sourceArtistID, targetArtistID int32) (*albummerge.Preview, error) {
	if err := validateMergePreviewIDs("artist", sourceArtistID, targetArtistID); err != nil {
		return nil, err
	}
	if _, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{ID: sourceArtistID}); err != nil {
		return nil, fmt.Errorf("PreviewArtistMerge: source artist: %w", err)
	}
	if _, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{ID: targetArtistID}); err != nil {
		return nil, fmt.Errorf("PreviewArtistMerge: target artist: %w", err)
	}
	data, err := s.Repository.ListAlbumMergeData(ctx, db.AlbumMergeDataOpts{
		ArtistIDs: []int32{sourceArtistID, targetArtistID},
	})
	if err != nil {
		return nil, fmt.Errorf("PreviewArtistMerge: %w", err)
	}
	preview := albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:           albummerge.ModeArtistMerge,
		SourceArtistID: sourceArtistID,
		TargetArtistID: targetArtistID,
		Albums:         data,
	})
	return &preview, nil
}

func (s *CatalogService) PreviewAlbumMerge(ctx context.Context, sourceAlbumID, targetAlbumID int32) (*albummerge.Preview, error) {
	if err := validateMergePreviewIDs("album", sourceAlbumID, targetAlbumID); err != nil {
		return nil, err
	}
	data, err := s.Repository.ListAlbumMergeData(ctx, db.AlbumMergeDataOpts{
		AlbumIDs: []int32{sourceAlbumID, targetAlbumID},
	})
	if err != nil {
		return nil, fmt.Errorf("PreviewAlbumMerge: %w", err)
	}
	foundSource, foundTarget := false, false
	for _, album := range data {
		if album.ID == sourceAlbumID {
			foundSource = true
		}
		if album.ID == targetAlbumID {
			foundTarget = true
		}
	}
	if !foundSource || !foundTarget {
		return nil, fmt.Errorf("PreviewAlbumMerge: %w", ErrNotFound)
	}
	preview := albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:          albummerge.ModeAlbumMerge,
		SourceAlbumID: sourceAlbumID,
		TargetAlbumID: targetAlbumID,
		Albums:        data,
	})
	return &preview, nil
}
