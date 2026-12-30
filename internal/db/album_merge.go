package db

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/models"
)

type AlbumMergeDataOpts struct {
	ArtistIDs []int32
	AlbumIDs  []int32
}

type AlbumMergeData struct {
	ID            int32
	Title         string
	MusicBrainzID *uuid.UUID
	Image         models.ImageList
	Aliases       []string
	Artists       []models.SimpleArtist
	Tracks        []AlbumMergeTrackData
}

type AlbumMergeTrackData struct {
	ID            int32
	Title         string
	MusicBrainzID *uuid.UUID
	Duration      int32
	Aliases       []string
	Artists       []models.SimpleArtist
	ListenTimes   []int64
}

type AlbumMergeSelection struct {
	AlbumIDs      []int32
	TargetAlbumID int32
}

type AlbumMergeResult struct {
	SourceAlbumID        int32
	TargetAlbumID        int32
	MatchedTracks        int
	MovedTracks          int
	ListensTransferred   int64
	ListenConflicts      int64
	Redirects            int
	AlbumMBIDTransferred bool
	AlbumMBIDConflict    bool
	TrackMBIDTransferred int
	TrackMBIDConflict    int
	Warnings             []string
}

type ArtistMergeResult struct {
	AlbumMerges        []AlbumMergeResult
	ListensTransferred int64
	ListenConflicts    int64
}

func ValidateAlbumMergeSelections(selections []AlbumMergeSelection) error {
	used := make(map[int32]struct{})
	for _, selection := range selections {
		if selection.TargetAlbumID <= 0 {
			return fmt.Errorf("%w: target album id must be positive", ErrInvalidInput)
		}
		if len(selection.AlbumIDs) < 2 {
			return fmt.Errorf("%w: album merge requires at least two albums", ErrInvalidInput)
		}
		seen := make(map[int32]struct{}, len(selection.AlbumIDs))
		hasTarget := false
		for _, id := range selection.AlbumIDs {
			if id <= 0 {
				return fmt.Errorf("%w: album id must be positive", ErrInvalidInput)
			}
			if _, ok := seen[id]; ok {
				return fmt.Errorf("%w: duplicate album in album merge selection", ErrInvalidInput)
			}
			seen[id] = struct{}{}
			if _, ok := used[id]; ok {
				return fmt.Errorf("%w: album selected in multiple album merges", ErrInvalidInput)
			}
			used[id] = struct{}{}
			if id == selection.TargetAlbumID {
				hasTarget = true
			}
		}
		if !hasTarget {
			return fmt.Errorf("%w: target album must be part of album merge selection", ErrInvalidInput)
		}
	}
	return nil
}
