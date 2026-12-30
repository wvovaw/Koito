package application

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/duplicates"
)

func (s *CatalogService) PreviewArtistMerge(ctx context.Context, fromArtistID, toArtistID int32) (*duplicates.Preview, error) {
	if fromArtistID <= 0 || toArtistID <= 0 {
		return nil, fmt.Errorf("%w: artist ids must be positive", ErrInvalidInput)
	}
	if fromArtistID == toArtistID {
		return nil, fmt.Errorf("%w: source and target artists must differ", ErrInvalidInput)
	}
	data, err := s.Repository.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{
		ArtistIDs: []int32{fromArtistID, toArtistID},
	})
	if err != nil {
		return nil, fmt.Errorf("PreviewArtistMerge: %w", err)
	}
	preview := duplicates.BuildPreview(duplicates.PreviewOptions{
		Mode:         duplicates.ModeArtistMerge,
		FromArtistID: fromArtistID,
		ToArtistID:   toArtistID,
		Releases:     data,
	})
	return &preview, nil
}

func (s *CatalogService) PreviewAlbumMerge(ctx context.Context, fromAlbumID, toAlbumID int32) (*duplicates.Preview, error) {
	if fromAlbumID <= 0 || toAlbumID <= 0 {
		return nil, fmt.Errorf("%w: album ids must be positive", ErrInvalidInput)
	}
	if fromAlbumID == toAlbumID {
		return nil, fmt.Errorf("%w: source and target albums must differ", ErrInvalidInput)
	}
	data, err := s.Repository.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{
		ReleaseIDs: []int32{fromAlbumID, toAlbumID},
	})
	if err != nil {
		return nil, fmt.Errorf("PreviewAlbumMerge: %w", err)
	}
	foundFrom, foundTo := false, false
	for _, release := range data {
		if release.ID == fromAlbumID {
			foundFrom = true
		}
		if release.ID == toAlbumID {
			foundTo = true
		}
	}
	if !foundFrom || !foundTo {
		return nil, fmt.Errorf("PreviewAlbumMerge: %w", ErrNotFound)
	}
	preview := duplicates.BuildPreview(duplicates.PreviewOptions{
		Mode:          duplicates.ModeAlbumMerge,
		FromReleaseID: fromAlbumID,
		ToReleaseID:   toAlbumID,
		Releases:      data,
	})
	return &preview, nil
}
