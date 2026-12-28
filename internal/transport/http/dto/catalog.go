package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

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

type ArtistMbidConflict struct {
	Error          string       `json:"error"`
	ExistingArtist SimpleArtist `json:"existing_artist"`
}

type SimpleTrack struct {
	ID      int32          `json:"id"`
	Title   string         `json:"title"`
	Artists []SimpleArtist `json:"artists"`
	Image   ImageList      `json:"image"`
}

type Alias struct {
	ID      int32  `json:"id,omitempty"`
	Alias   string `json:"alias"`
	Source  string `json:"source"`
	Primary bool   `json:"is_primary"`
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
	models.ArtistCountry
	models.ArtistResolution
}

type ArtistResolutionCandidate struct {
	MbzID          uuid.UUID `json:"musicbrainz_id"`
	Name           string    `json:"name"`
	Disambiguation *string   `json:"disambiguation"`
	Country        *string   `json:"country"`
	Area           *string   `json:"area"`
	Type           *string   `json:"type"`
	Gender         *string   `json:"gender"`
	BeginDate      *string   `json:"begin_date"`
	EndDate        *string   `json:"end_date"`
	Ended          bool      `json:"ended"`
	Score          int32     `json:"score"`
	Aliases        []string  `json:"aliases"`
}

type ArtistResolutionCandidatesResponse struct {
	Candidates []ArtistResolutionCandidate `json:"candidates"`
	FetchedAt  *int64                      `json:"fetched_at"`
}

type Album struct {
	ID             int32          `json:"id"`
	MbzID          *uuid.UUID     `json:"musicbrainz_id"`
	Title          string         `json:"title"`
	Image          ImageList      `json:"image"`
	Artists        []SimpleArtist `json:"artists"`
	VariousArtists bool           `json:"is_various_artists"`
	ListenCount    int64          `json:"listen_count"`
	TimeListened   int64          `json:"time_listened"`
	FirstListen    int64          `json:"first_listen"`
	AllTimeRank    int64          `json:"all_time_rank"`
}

type Track struct {
	ID           int32          `json:"id"`
	Title        string         `json:"title"`
	Artists      []SimpleArtist `json:"artists"`
	MbzID        *uuid.UUID     `json:"musicbrainz_id"`
	ListenCount  int64          `json:"listen_count"`
	Duration     int32          `json:"duration"`
	Image        ImageList      `json:"image"`
	AlbumID      int32          `json:"album_id"`
	TimeListened int64          `json:"time_listened"`
	FirstListen  int64          `json:"first_listen"`
	AllTimeRank  int64          `json:"all_time_rank"`
}

type TrackRedirect struct {
	ID            int32     `json:"id"`
	SourceArtist  string    `json:"source_artist"`
	SourceTitle   string    `json:"source_title"`
	SourceAlbum   string    `json:"source_album,omitempty"`
	TargetTrackID int32     `json:"target_track_id"`
	TargetTitle   string    `json:"target_title"`
	TargetArtist  string    `json:"target_artist"`
	TargetImage   ImageList `json:"target_image"`
	Origin        string    `json:"origin"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
}

func MapImageList(src models.ImageList) ImageList {
	return ImageList{
		XS:     src.XS,
		Small:  src.Small,
		Medium: src.Medium,
		Large:  src.Large,
		XL:     src.XL,
	}
}

func MapSimpleArtist(src models.SimpleArtist) SimpleArtist {
	return SimpleArtist{ID: src.ID, Name: src.Name}
}

func MapSimpleArtists(src []models.SimpleArtist) []SimpleArtist {
	return mapSlice(src, MapSimpleArtist)
}

func MapSimpleTrack(src models.SimpleTrack) SimpleTrack {
	return SimpleTrack{
		ID:      src.ID,
		Title:   src.Title,
		Artists: MapSimpleArtists(src.Artists),
		Image:   MapImageList(src.Image),
	}
}

func MapAlias(src models.Alias) Alias {
	return Alias{
		ID:      src.ID,
		Alias:   src.Alias,
		Source:  src.Source,
		Primary: src.Primary,
	}
}

func MapAliases(src []models.Alias) []Alias {
	return mapSlice(src, MapAlias)
}

func MapArtist(src *models.Artist) Artist {
	if src == nil {
		return Artist{Aliases: []string{}}
	}
	aliases := make([]string, len(src.Aliases))
	copy(aliases, src.Aliases)
	return Artist{
		ID:           src.ID,
		MbzID:        cloneUUID(src.MbzID),
		Name:         src.Name,
		Aliases:      aliases,
		Image:        MapImageList(src.Image),
		ListenCount:  src.ListenCount,
		TimeListened: src.TimeListened,
		FirstListen:  src.FirstListen,
		IsPrimary:    src.IsPrimary,
		AllTimeRank:  src.AllTimeRank,
		ArtistCountry: models.ArtistCountry{
			Country: src.Country,
		},
		ArtistResolution: models.ArtistResolution{
			Status: src.Status,
			Reason: cloneResolutionReason(src.Reason),
		},
	}
}

func cloneResolutionReason(reason *models.ArtistResolutionReason) *models.ArtistResolutionReason {
	if reason == nil {
		return nil
	}
	v := *reason
	return &v
}

func MapArtists(src []*models.Artist) []Artist {
	return mapSlice(src, MapArtist)
}

func MapArtistResolutionCandidate(src models.ArtistResolutionCandidate) ArtistResolutionCandidate {
	aliases := make([]string, len(src.Aliases))
	copy(aliases, src.Aliases)
	return ArtistResolutionCandidate{
		MbzID:          src.MbzID,
		Name:           src.Name,
		Disambiguation: nullableString(src.Disambiguation),
		Country:        nullableString(src.Country),
		Area:           nullableString(src.Area),
		Type:           nullableString(src.Type),
		Gender:         nullableString(src.Gender),
		BeginDate:      nullableString(src.BeginDate),
		EndDate:        nullableString(src.EndDate),
		Ended:          src.Ended,
		Score:          int32(src.Score),
		Aliases:        aliases,
	}
}

func MapArtistResolutionCandidates(src []models.ArtistResolutionCandidate, fetchedAt *time.Time) ArtistResolutionCandidatesResponse {
	var fetchedAtUnix *int64
	if fetchedAt != nil {
		v := fetchedAt.Unix()
		fetchedAtUnix = &v
	}
	return ArtistResolutionCandidatesResponse{
		Candidates: mapSlice(src, MapArtistResolutionCandidate),
		FetchedAt:  fetchedAtUnix,
	}
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	v := value
	return &v
}

func MapAlbum(src *models.Album) Album {
	if src == nil {
		return Album{Artists: []SimpleArtist{}}
	}
	return Album{
		ID:             src.ID,
		MbzID:          cloneUUID(src.MbzID),
		Title:          src.Title,
		Image:          MapImageList(src.Image),
		Artists:        MapSimpleArtists(src.Artists),
		VariousArtists: src.VariousArtists,
		ListenCount:    src.ListenCount,
		TimeListened:   src.TimeListened,
		FirstListen:    src.FirstListen,
		AllTimeRank:    src.AllTimeRank,
	}
}

func MapAlbums(src []*models.Album) []Album {
	return mapSlice(src, MapAlbum)
}

func MapTrack(src *models.Track) Track {
	if src == nil {
		return Track{Artists: []SimpleArtist{}}
	}
	return Track{
		ID:           src.ID,
		Title:        src.Title,
		Artists:      MapSimpleArtists(src.Artists),
		MbzID:        cloneUUID(src.MbzID),
		ListenCount:  src.ListenCount,
		Duration:     src.Duration,
		Image:        MapImageList(src.Image),
		AlbumID:      src.AlbumID,
		TimeListened: src.TimeListened,
		FirstListen:  src.FirstListen,
		AllTimeRank:  src.AllTimeRank,
	}
}

func MapTracks(src []*models.Track) []Track {
	return mapSlice(src, MapTrack)
}

func MapTrackRedirect(src *models.TrackRedirect) TrackRedirect {
	if src == nil {
		return TrackRedirect{}
	}
	return TrackRedirect{
		ID:            src.ID,
		SourceArtist:  src.SourceArtist,
		SourceTitle:   src.SourceTitle,
		SourceAlbum:   src.SourceAlbum,
		TargetTrackID: src.TargetTrackID,
		TargetTitle:   src.TargetTitle,
		TargetArtist:  src.TargetArtist,
		TargetImage:   MapImageList(src.TargetImage),
		Origin:        src.Origin,
		Enabled:       src.Enabled,
		CreatedAt:     src.CreatedAt,
	}
}

func MapTrackRedirects(src []*models.TrackRedirect) []TrackRedirect {
	return mapSlice(src, MapTrackRedirect)
}

func MapRankedArtists(src []db.RankedItem[*models.Artist]) []Ranked[Artist] {
	return mapRankedSlice(src, MapArtist)
}

func MapPaginatedArtists(src *db.PaginatedResponse[db.RankedItem[*models.Artist]]) Paginated[Ranked[Artist]] {
	return mapPaginatedRanked(src, MapArtist)
}

func MapRankedAlbums(src []db.RankedItem[*models.Album]) []Ranked[Album] {
	return mapRankedSlice(src, MapAlbum)
}

func MapPaginatedAlbums(src *db.PaginatedResponse[db.RankedItem[*models.Album]]) Paginated[Ranked[Album]] {
	return mapPaginatedRanked(src, MapAlbum)
}

func MapRankedTracks(src []db.RankedItem[*models.Track]) []Ranked[Track] {
	return mapRankedSlice(src, MapTrack)
}

func MapPaginatedTracks(src *db.PaginatedResponse[db.RankedItem[*models.Track]]) Paginated[Ranked[Track]] {
	return mapPaginatedRanked(src, MapTrack)
}

func cloneUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}
