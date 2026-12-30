package duplicates

import (
	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/models"
)

type Mode string

const (
	ModeArtistMerge Mode = "artist_merge"
	ModeAlbumMerge  Mode = "album_merge"
)

type Tier string

const (
	TierA      Tier = "A"
	TierB      Tier = "B"
	TierC      Tier = "C"
	TierD      Tier = "D"
	TierHidden Tier = "hidden"
)

type TitleMatchKind string

const (
	TitleMatchRaw      TitleMatchKind = "raw"
	TitleMatchN1       TitleMatchKind = "n1"
	TitleMatchN2       TitleMatchKind = "n2"
	TitleMatchN3       TitleMatchKind = "n3"
	TitleMatchBase     TitleMatchKind = "base"
	TitleMatchFuzzyHi  TitleMatchKind = "fuzzy_hi"
	TitleMatchFuzzyMid TitleMatchKind = "fuzzy_mid"
	TitleMatchNone     TitleMatchKind = "none"
)

type TrackMatchKind string

const (
	TrackMatchExactMultitrack TrackMatchKind = "exact_multitrack"
	TrackMatchExactSingle     TrackMatchKind = "exact_single"
	TrackMatchContainment     TrackMatchKind = "containment"
	TrackMatchSingleSubset    TrackMatchKind = "single_subset"
	TrackMatchJaccard         TrackMatchKind = "jaccard"
	TrackMatchPartialOverlap  TrackMatchKind = "partial_overlap"
	TrackMatchSmallOverlap    TrackMatchKind = "small_overlap"
	TrackMatchDisjoint        TrackMatchKind = "disjoint"
	TrackMatchNone            TrackMatchKind = "none"
)

type WarningCode string

const (
	WarningDifferentMBID   WarningCode = "different_mbid"
	WarningMultiArtist     WarningCode = "multi_artist"
	WarningEdition         WarningCode = "edition"
	WarningTransliteration WarningCode = "transliteration"
	WarningListenConflicts WarningCode = "listen_conflicts"
)

type Warning struct {
	Code    WarningCode `json:"code"`
	Message string      `json:"message"`
}

type ArtistRef struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

type PreviewScope struct {
	FromArtistID  int32 `json:"from_artist_id,omitempty"`
	ToArtistID    int32 `json:"to_artist_id,omitempty"`
	FromReleaseID int32 `json:"from_release_id,omitempty"`
	ToReleaseID   int32 `json:"to_release_id,omitempty"`
}

type Preview struct {
	Mode       Mode               `json:"mode"`
	Scope      PreviewScope       `json:"scope"`
	Releases   []ReleasePreview   `json:"releases"`
	Pairs      []PairPreview      `json:"pairs"`
	Components []ComponentPreview `json:"components"`
}

type ReleasePreview struct {
	ID            int32            `json:"id"`
	Title         string           `json:"title"`
	MusicBrainzID *uuid.UUID       `json:"musicbrainz_id"`
	Image         models.ImageList `json:"image"`
	Artists       []ArtistRef      `json:"artists"`
	Aliases       []string         `json:"aliases"`
	ListenCount   int64            `json:"listen_count"`
	Tracks        []TrackPreview   `json:"tracks"`
}

type TrackPreview struct {
	ID            int32       `json:"id"`
	Title         string      `json:"title"`
	MusicBrainzID *uuid.UUID  `json:"musicbrainz_id"`
	Duration      int32       `json:"duration"`
	Aliases       []string    `json:"aliases"`
	Artists       []ArtistRef `json:"artists"`
	ListenCount   int64       `json:"listen_count"`
}

type MatchedTrack struct {
	SourceTrackID int32  `json:"source_track_id"`
	TargetTrackID int32  `json:"target_track_id"`
	SourceTitle   string `json:"source_title"`
	TargetTitle   string `json:"target_title"`
}

type RedirectPreview struct {
	SourceArtist  string `json:"source_artist"`
	SourceTitle   string `json:"source_title"`
	SourceAlbum   string `json:"source_album"`
	TargetTrackID int32  `json:"target_track_id"`
}

type ReleaseMergePreview struct {
	SourceReleaseID       int32             `json:"source_release_id"`
	TargetReleaseID       int32             `json:"target_release_id"`
	MatchedTracks         []MatchedTrack    `json:"matched_tracks"`
	UnmatchedSourceTracks []TrackPreview    `json:"unmatched_source_tracks"`
	UnmatchedTargetTracks []TrackPreview    `json:"unmatched_target_tracks"`
	ListensToTransfer     int64             `json:"listens_to_transfer"`
	ListenConflicts       int64             `json:"listen_conflicts"`
	AliasesToPreserve     []string          `json:"aliases_to_preserve"`
	Redirects             []RedirectPreview `json:"redirects"`
	Warnings              []Warning         `json:"warnings"`
}

type PairPreview struct {
	FromReleaseID         int32             `json:"from_release_id"`
	ToReleaseID           int32             `json:"to_release_id"`
	Confidence            int               `json:"confidence"`
	Tier                  Tier              `json:"tier"`
	Preselected           bool              `json:"preselected"`
	TitleMatch            TitleMatchKind    `json:"title_match"`
	TitleBonus            int               `json:"title_bonus"`
	TrackMatch            TrackMatchKind    `json:"track_match"`
	TrackScore            float64           `json:"track_score"`
	SuggestedSurvivorID   int32             `json:"suggested_survivor_id"`
	PrimaryTitle          string            `json:"primary_title"`
	AlternativeTitles     []string          `json:"alternative_titles"`
	MatchedTracks         []MatchedTrack    `json:"matched_tracks"`
	UnmatchedSourceTracks []TrackPreview    `json:"unmatched_source_tracks"`
	UnmatchedTargetTracks []TrackPreview    `json:"unmatched_target_tracks"`
	ListensToTransfer     int64             `json:"listens_to_transfer"`
	ListenConflicts       int64             `json:"listen_conflicts"`
	AliasesToPreserve     []string          `json:"aliases_to_preserve"`
	Redirects             []RedirectPreview `json:"redirects"`
	Warnings              []Warning         `json:"warnings"`
}

type ComponentPreview struct {
	ReleaseIDs          []int32               `json:"release_ids"`
	SuggestedSurvivorID int32                 `json:"suggested_survivor_id"`
	PrimaryTitle        string                `json:"primary_title"`
	AlternativeTitles   []string              `json:"alternative_titles"`
	Confidence          int                   `json:"confidence"`
	Tier                Tier                  `json:"tier"`
	Preselected         bool                  `json:"preselected"`
	Warnings            []Warning             `json:"warnings"`
	Merges              []ReleaseMergePreview `json:"merges"`
	ListensToTransfer   int64                 `json:"listens_to_transfer"`
	ListenConflicts     int64                 `json:"listen_conflicts"`
	UnmatchedTrackCount int                   `json:"unmatched_track_count"`
}
