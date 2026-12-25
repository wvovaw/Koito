package models

import (
	"slices"

	"github.com/google/uuid"
)

type InformationSource string

const (
	InformationSourceInferred     InformationSource = "Inferred"
	InformationSourceMusicBrainz  InformationSource = "MusicBrainz"
	InformationSourceSearch       InformationSource = "Search"
	InformationSourceUserProvided InformationSource = "User"
)

type ArtistResolutionStatus string

const (
	ArtistResolutionPending     ArtistResolutionStatus = "pending"
	ArtistResolutionResolved    ArtistResolutionStatus = "resolved"
	ArtistResolutionNeedsReview ArtistResolutionStatus = "needs_review"
)

type ArtistResolutionReason string

const (
	ArtistResolutionReasonNotFound  ArtistResolutionReason = "not_found"
	ArtistResolutionReasonAmbiguous ArtistResolutionReason = "ambiguous"
	ArtistResolutionReasonNoCountry ArtistResolutionReason = "no_country"
)

var artistResolutionReasons = []ArtistResolutionReason{
	ArtistResolutionReasonNotFound,
	ArtistResolutionReasonAmbiguous,
	ArtistResolutionReasonNoCountry,
}

func IsValidArtistResolutionReason(reason ArtistResolutionReason) bool {
	return slices.Contains(artistResolutionReasons, reason)
}

type ArtistResolution struct {
	Status ArtistResolutionStatus  `json:"resolution_status,omitempty"`
	Reason *ArtistResolutionReason `json:"resolution_reason,omitempty"`
}

type ArtistCountry struct {
	Country string            `json:"country,omitempty"`
	Source  InformationSource `json:"-"`
}

type ArtistResolutionCandidate struct {
	MbzID          uuid.UUID
	Name           string
	Disambiguation string
	Country        string
	Area           string
	Type           string
	Gender         string
	BeginDate      string
	EndDate        string
	Ended          bool
	Score          int
	Aliases        []string
	Position       int
}

type Artist struct {
	ID           int32      `json:"id"`
	MbzID        *uuid.UUID `json:"musicbrainz_id"`
	Name         string     `json:"name"`
	Aliases      []string   `json:"aliases"`
	Image        ImageList  `json:"image"`
	ListenCount  int64      `json:"listen_count"`
	TimeListened int64      `json:"time_listened"`
	FirstListen  int64      `json:"first_listen"`
	IsPrimary    bool       `json:"is_primary,omitempty"`
	AllTimeRank  int64      `json:"all_time_rank"`
	ArtistCountry
	ArtistResolution
}

type ImageList struct {
	XS     string `json:"xs"`
	Small  string `json:"small"`
	Medium string `json:"medium"`
	Large  string `json:"large"`
	XL     string `json:"xl"`
}

type SimpleArtist struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

type ArtistWithFullAliases struct {
	ID           int32      `json:"id"`
	MbzID        *uuid.UUID `json:"musicbrainz_id"`
	Name         string     `json:"name"`
	Aliases      []Alias    `json:"aliases"`
	Image        *uuid.UUID `json:"image"`
	ImageSource  string     `json:"image_source,omitempty"`
	ListenCount  int64      `json:"listen_count"`
	TimeListened int64      `json:"time_listened"`
	FirstListen  int64      `json:"first_listen"`
	IsPrimary    bool       `json:"is_primary,omitempty"`
}
