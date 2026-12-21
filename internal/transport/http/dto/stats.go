package dto

import (
	"time"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
)

type StatsResponse struct {
	ListenCount     int64   `json:"listen_count"`
	TrackCount      int64   `json:"track_count"`
	AlbumCount      int64   `json:"album_count"`
	ArtistCount     int64   `json:"artist_count"`
	MinutesListened int64   `json:"minutes_listened"`
	DaysActive      int     `json:"days_active"`
	LongestStreak   int     `json:"longest_streak"`
	AvgDailyPlays   float32 `json:"avg_daily_plays"`
	TracksPerArtist float32 `json:"tracks_per_artist"`
	AlbumsPerArtist float32 `json:"albums_per_artist"`
}

type Summary struct {
	Title            string           `json:"title,omitempty"`
	TopArtists       []Ranked[Artist] `json:"top_artists"`
	TopAlbums        []Ranked[Album]  `json:"top_albums"`
	TopTracks        []Ranked[Track]  `json:"top_tracks"`
	MinutesListened  int              `json:"minutes_listened"`
	AvgMinutesPerDay int              `json:"avg_minutes_listened_per_day"`
	Plays            int              `json:"plays"`
	AvgPlaysPerDay   float32          `json:"avg_plays_per_day"`
	UniqueTracks     int              `json:"unique_tracks"`
	UniqueAlbums     int              `json:"unique_albums"`
	UniqueArtists    int              `json:"unique_artists"`
	NewTracks        int              `json:"new_tracks"`
	NewAlbums        int              `json:"new_albums"`
	NewArtists       int              `json:"new_artists"`
}

type ArtistCountryCount struct {
	Country     string `json:"country"`
	ArtistCount int64  `json:"artist_count"`
}

type ArtistCountriesResponse struct {
	Countries          []ArtistCountryCount `json:"countries"`
	UnknownArtistCount int64                `json:"unknown_artist_count"`
	PendingArtistCount int64                `json:"pending_artist_count"`
	BackfillActive     bool                 `json:"country_backfill_active"`
}

type InterestBucket struct {
	BucketStart time.Time `json:"bucket_start"`
	BucketEnd   time.Time `json:"bucket_end"`
	ListenCount int64     `json:"listen_count"`
}

type SearchResponse struct {
	Artists []Artist `json:"artists"`
	Albums  []Album  `json:"albums"`
	Tracks  []Track  `json:"tracks"`
}

func MapStatsResponse(src *application.StatsResponse) StatsResponse {
	if src == nil {
		return StatsResponse{}
	}
	return StatsResponse{
		ListenCount:     src.ListenCount,
		TrackCount:      src.TrackCount,
		AlbumCount:      src.AlbumCount,
		ArtistCount:     src.ArtistCount,
		MinutesListened: src.MinutesListened,
		DaysActive:      src.DaysActive,
		LongestStreak:   src.LongestStreak,
		AvgDailyPlays:   src.AvgDailyPlays,
		TracksPerArtist: src.TracksPerArtist,
		AlbumsPerArtist: src.AlbumsPerArtist,
	}
}

func MapSummary(src *application.Summary) Summary {
	if src == nil {
		return Summary{
			TopArtists: []Ranked[Artist]{},
			TopAlbums:  []Ranked[Album]{},
			TopTracks:  []Ranked[Track]{},
		}
	}
	return Summary{
		Title:            src.Title,
		TopArtists:       MapRankedArtists(src.TopArtists),
		TopAlbums:        MapRankedAlbums(src.TopAlbums),
		TopTracks:        MapRankedTracks(src.TopTracks),
		MinutesListened:  src.MinutesListened,
		AvgMinutesPerDay: src.AvgMinutesPerDay,
		Plays:            src.Plays,
		AvgPlaysPerDay:   src.AvgPlaysPerDay,
		UniqueTracks:     src.UniqueTracks,
		UniqueAlbums:     src.UniqueAlbums,
		UniqueArtists:    src.UniqueArtists,
		NewTracks:        src.NewTracks,
		NewAlbums:        src.NewAlbums,
		NewArtists:       src.NewArtists,
	}
}

func MapArtistCountryCount(src db.ArtistCountryCount) ArtistCountryCount {
	return ArtistCountryCount{
		Country:     src.Country,
		ArtistCount: src.ArtistCount,
	}
}

func MapArtistCountriesResponse(src *application.ArtistCountriesResponse) ArtistCountriesResponse {
	if src == nil {
		return ArtistCountriesResponse{Countries: []ArtistCountryCount{}}
	}
	return ArtistCountriesResponse{
		Countries:          mapSlice(src.Countries, MapArtistCountryCount),
		UnknownArtistCount: src.UnknownArtistCount,
		PendingArtistCount: src.PendingArtistCount,
		BackfillActive:     src.BackfillActive,
	}
}

func MapInterestBucket(src db.InterestBucket) InterestBucket {
	return InterestBucket{
		BucketStart: src.BucketStart,
		BucketEnd:   src.BucketEnd,
		ListenCount: src.ListenCount,
	}
}

func MapInterestBuckets(src []db.InterestBucket) []InterestBucket {
	return mapSlice(src, MapInterestBucket)
}

func MapSearchResponse(src *application.SearchResults) SearchResponse {
	if src == nil {
		return SearchResponse{
			Artists: []Artist{},
			Albums:  []Album{},
			Tracks:  []Track{},
		}
	}
	return SearchResponse{
		Artists: MapArtists(src.Artists),
		Albums:  MapAlbums(src.Albums),
		Tracks:  MapTracks(src.Tracks),
	}
}
