package models

import "github.com/google/uuid"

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

type Artist struct {
	ID               int32                   `json:"id"`
	MbzID            *uuid.UUID              `json:"musicbrainz_id"`
	Name             string                  `json:"name"`
	Aliases          []string                `json:"aliases"`
	Image            ImageList               `json:"image"`
	ListenCount      int64                   `json:"listen_count"`
	TimeListened     int64                   `json:"time_listened"`
	FirstListen      int64                   `json:"first_listen"`
	IsPrimary        bool                    `json:"is_primary,omitempty"`
	AllTimeRank      int64                   `json:"all_time_rank"`
	Country          string                  `json:"country,omitempty"`
	ResolutionStatus ArtistResolutionStatus  `json:"resolution_status,omitempty"`
	ResolutionReason *ArtistResolutionReason `json:"resolution_reason,omitempty"`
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
