package db

import (
	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/models"
)

type ReleaseDuplicateOpts struct {
	ArtistIDs  []int32
	ReleaseIDs []int32
}

type ReleaseDuplicateData struct {
	ID            int32
	Title         string
	MusicBrainzID *uuid.UUID
	Image         models.ImageList
	Aliases       []string
	Artists       []models.SimpleArtist
	Tracks        []ReleaseDuplicateTrackData
}

type ReleaseDuplicateTrackData struct {
	ID            int32
	Title         string
	MusicBrainzID *uuid.UUID
	Duration      int32
	Aliases       []string
	Artists       []models.SimpleArtist
	ListenTimes   []int64
}
