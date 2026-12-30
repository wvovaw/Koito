package db

import (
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

type ReleaseMergeResult struct {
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
	ReleaseMerges      []ReleaseMergeResult
	ListensTransferred int64
	ListenConflicts    int64
}
