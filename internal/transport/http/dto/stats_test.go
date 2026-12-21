package dto_test

import (
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestMapStatsResponse(t *testing.T) {
	got := dto.MapStatsResponse(&application.StatsResponse{
		ListenCount:     1,
		TrackCount:      2,
		AlbumCount:      3,
		ArtistCount:     4,
		MinutesListened: 5,
		DaysActive:      6,
		LongestStreak:   7,
		AvgDailyPlays:   1.5,
		TracksPerArtist: 2.5,
		AlbumsPerArtist: 3.5,
	})
	assert.Equal(t, dto.StatsResponse{
		ListenCount:     1,
		TrackCount:      2,
		AlbumCount:      3,
		ArtistCount:     4,
		MinutesListened: 5,
		DaysActive:      6,
		LongestStreak:   7,
		AvgDailyPlays:   1.5,
		TracksPerArtist: 2.5,
		AlbumsPerArtist: 3.5,
	}, got)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	for _, key := range []string{
		"listen_count", "track_count", "album_count", "artist_count",
		"minutes_listened", "days_active", "longest_streak",
		"avg_daily_plays", "tracks_per_artist", "albums_per_artist",
	} {
		assert.Contains(t, raw, key)
	}
}

func TestMapSummary(t *testing.T) {
	mbid := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	got := dto.MapSummary(&application.Summary{
		Title: "Summary",
		TopArtists: []db.RankedItem[*models.Artist]{
			{Rank: 1, Item: &models.Artist{ID: 1, Name: "Artist", MbzID: &mbid}},
		},
		TopAlbums: []db.RankedItem[*models.Album]{
			{Rank: 2, Item: &models.Album{ID: 2, Title: "Album"}},
		},
		TopTracks: []db.RankedItem[*models.Track]{
			{Rank: 3, Item: &models.Track{ID: 3, Title: "Track"}},
		},
		MinutesListened:  10,
		AvgMinutesPerDay: 11,
		Plays:            12,
		AvgPlaysPerDay:   1.25,
		UniqueTracks:     13,
		UniqueAlbums:     14,
		UniqueArtists:    15,
		NewTracks:        16,
		NewAlbums:        17,
		NewArtists:       18,
	})

	assert.Equal(t, "Summary", got.Title)
	require.Len(t, got.TopArtists, 1)
	assert.Equal(t, int64(1), got.TopArtists[0].Rank)
	assert.Equal(t, int32(1), got.TopArtists[0].Item.ID)
	require.NotNil(t, got.TopArtists[0].Item.MbzID)
	assert.Equal(t, mbid, *got.TopArtists[0].Item.MbzID)
	assert.NotNil(t, got.TopArtists[0].Item.Aliases)
	require.Len(t, got.TopAlbums, 1)
	assert.Equal(t, int32(2), got.TopAlbums[0].Item.ID)
	assert.NotNil(t, got.TopAlbums[0].Item.Artists)
	require.Len(t, got.TopTracks, 1)
	assert.Equal(t, int32(3), got.TopTracks[0].Item.ID)
	assert.NotNil(t, got.TopTracks[0].Item.Artists)
	assert.Equal(t, 10, got.MinutesListened)
	assert.Equal(t, 11, got.AvgMinutesPerDay)
	assert.Equal(t, 12, got.Plays)
	assert.Equal(t, float32(1.25), got.AvgPlaysPerDay)
	assert.Equal(t, 13, got.UniqueTracks)
	assert.Equal(t, 14, got.UniqueAlbums)
	assert.Equal(t, 15, got.UniqueArtists)
	assert.Equal(t, 16, got.NewTracks)
	assert.Equal(t, 17, got.NewAlbums)
	assert.Equal(t, 18, got.NewArtists)

	empty := dto.MapSummary(&application.Summary{})
	assert.NotNil(t, empty.TopArtists)
	assert.NotNil(t, empty.TopAlbums)
	assert.NotNil(t, empty.TopTracks)
	assert.Empty(t, empty.TopArtists)
	assert.Empty(t, empty.TopAlbums)
	assert.Empty(t, empty.TopTracks)

	body, err := json.Marshal(empty)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.NotContains(t, raw, "title")
	assert.Equal(t, []any{}, raw["top_artists"])
	assert.Equal(t, []any{}, raw["top_albums"])
	assert.Equal(t, []any{}, raw["top_tracks"])

	nilSummary := dto.MapSummary(nil)
	assert.NotNil(t, nilSummary.TopArtists)
	assert.NotNil(t, nilSummary.TopAlbums)
	assert.NotNil(t, nilSummary.TopTracks)
}

func TestMapSummaryTitleAndJSONShape(t *testing.T) {
	got := dto.MapSummary(&application.Summary{
		Title:            "20XX Rewind",
		TopArtists:       []db.RankedItem[*models.Artist]{},
		TopAlbums:        []db.RankedItem[*models.Album]{},
		TopTracks:        []db.RankedItem[*models.Track]{},
		MinutesListened:  10,
		AvgMinutesPerDay: 2,
		Plays:            7,
		AvgPlaysPerDay:   1.5,
		UniqueTracks:     3,
		UniqueAlbums:     2,
		UniqueArtists:    1,
		NewTracks:        4,
		NewAlbums:        5,
		NewArtists:       6,
	})
	assert.Equal(t, "20XX Rewind", got.Title)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Equal(t, []string{
		"avg_minutes_listened_per_day",
		"avg_plays_per_day",
		"minutes_listened",
		"new_albums",
		"new_artists",
		"new_tracks",
		"plays",
		"title",
		"top_albums",
		"top_artists",
		"top_tracks",
		"unique_albums",
		"unique_artists",
		"unique_tracks",
	}, sortedKeys(raw))
	assert.Equal(t, []any{}, raw["top_artists"])
	assert.Equal(t, []any{}, raw["top_albums"])
	assert.Equal(t, []any{}, raw["top_tracks"])
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestMapArtistCountriesResponse(t *testing.T) {
	got := dto.MapArtistCountriesResponse(&application.ArtistCountriesResponse{
		Countries:          []db.ArtistCountryCount{{Country: "US", ArtistCount: 4}},
		UnknownArtistCount: 5,
		PendingArtistCount: 6,
		BackfillActive:     true,
	})
	assert.Equal(t, []dto.ArtistCountryCount{{Country: "US", ArtistCount: 4}}, got.Countries)
	assert.Equal(t, int64(5), got.UnknownArtistCount)
	assert.Equal(t, int64(6), got.PendingArtistCount)
	assert.True(t, got.BackfillActive)

	empty := dto.MapArtistCountriesResponse(&application.ArtistCountriesResponse{})
	assert.NotNil(t, empty.Countries)
	assert.Empty(t, empty.Countries)

	body, err := json.Marshal(empty)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Equal(t, []any{}, raw["countries"])
}

func TestMapInterestBuckets(t *testing.T) {
	start := time.Unix(1700000000, 0).UTC()
	end := time.Unix(1700086400, 0).UTC()
	got := dto.MapInterestBuckets([]db.InterestBucket{{BucketStart: start, BucketEnd: end, ListenCount: 3}})
	require.Len(t, got, 1)
	assert.True(t, start.Equal(got[0].BucketStart))
	assert.True(t, end.Equal(got[0].BucketEnd))
	assert.Equal(t, int64(3), got[0].ListenCount)

	empty := dto.MapInterestBuckets(nil)
	assert.NotNil(t, empty)
	assert.Empty(t, empty)
}

func TestMapSearchResponse(t *testing.T) {
	got := dto.MapSearchResponse(&application.SearchResults{
		Artists: []*models.Artist{{ID: 1, Name: "Artist"}},
		Albums:  []*models.Album{{ID: 2, Title: "Album"}},
		Tracks:  []*models.Track{{ID: 3, Title: "Track"}},
	})
	require.Len(t, got.Artists, 1)
	require.Len(t, got.Albums, 1)
	require.Len(t, got.Tracks, 1)
	assert.NotNil(t, got.Artists[0].Aliases)
	assert.NotNil(t, got.Albums[0].Artists)
	assert.NotNil(t, got.Tracks[0].Artists)

	empty := dto.MapSearchResponse(&application.SearchResults{})
	assert.NotNil(t, empty.Artists)
	assert.NotNil(t, empty.Albums)
	assert.NotNil(t, empty.Tracks)
	assert.Empty(t, empty.Artists)
	assert.Empty(t, empty.Albums)
	assert.Empty(t, empty.Tracks)

	body, err := json.Marshal(empty)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Equal(t, []any{}, raw["artists"])
	assert.Equal(t, []any{}, raw["albums"])
	assert.Equal(t, []any{}, raw["tracks"])

	nilResp := dto.MapSearchResponse(nil)
	assert.NotNil(t, nilResp.Artists)
	assert.NotNil(t, nilResp.Albums)
	assert.NotNil(t, nilResp.Tracks)
}
