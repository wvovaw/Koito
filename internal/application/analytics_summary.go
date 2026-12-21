package application

import (
	"context"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type Summary struct {
	Title            string                          `json:"title,omitempty"`
	TopArtists       []db.RankedItem[*models.Artist] `json:"top_artists"` // ListenCount and TimeListened are overridden with stats from timeframe
	TopAlbums        []db.RankedItem[*models.Album]  `json:"top_albums"`  // ListenCount and TimeListened are overridden with stats from timeframe
	TopTracks        []db.RankedItem[*models.Track]  `json:"top_tracks"`  // ListenCount and TimeListened are overridden with stats from timeframe
	MinutesListened  int                             `json:"minutes_listened"`
	AvgMinutesPerDay int                             `json:"avg_minutes_listened_per_day"`
	Plays            int                             `json:"plays"`
	AvgPlaysPerDay   float32                         `json:"avg_plays_per_day"`
	UniqueTracks     int                             `json:"unique_tracks"`
	UniqueAlbums     int                             `json:"unique_albums"`
	UniqueArtists    int                             `json:"unique_artists"`
	NewTracks        int                             `json:"new_tracks"`
	NewAlbums        int                             `json:"new_albums"`
	NewArtists       int                             `json:"new_artists"`
}

func (s *AnalyticsService) GenerateSummary(ctx context.Context, timeframe db.Timeframe) (*Summary, error) {
	summary := new(Summary)

	topArtists, err := s.Repository.GetTopArtistsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopArtists = topArtists.Items
	// replace ListenCount and TimeListened with stats from timeframe
	artistIDs := make([]int32, len(summary.TopArtists))
	for i := range summary.TopArtists {
		artistIDs[i] = summary.TopArtists[i].Item.ID
	}
	artistStats, err := s.Repository.GetArtistStats(ctx, timeframe, artistIDs)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	for i := range summary.TopArtists {
		stats := artistStats[summary.TopArtists[i].Item.ID]
		summary.TopArtists[i].Item.TimeListened = stats.TimeListened
		summary.TopArtists[i].Item.ListenCount = stats.ListenCount
	}

	topAlbums, err := s.Repository.GetTopAlbumsPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopAlbums = topAlbums.Items
	// replace ListenCount and TimeListened with stats from timeframe
	albumIDs := make([]int32, len(summary.TopAlbums))
	for i := range summary.TopAlbums {
		albumIDs[i] = summary.TopAlbums[i].Item.ID
	}
	albumStats, err := s.Repository.GetAlbumStats(ctx, timeframe, albumIDs)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	for i := range summary.TopAlbums {
		stats := albumStats[summary.TopAlbums[i].Item.ID]
		summary.TopAlbums[i].Item.TimeListened = stats.TimeListened
		summary.TopAlbums[i].Item.ListenCount = stats.ListenCount
	}

	topTracks, err := s.Repository.GetTopTracksPaginated(ctx, db.GetItemsOpts{Page: 1, Limit: 5, Timeframe: timeframe})
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.TopTracks = topTracks.Items
	// replace ListenCount and TimeListened with stats from timeframe
	trackIDs := make([]int32, len(summary.TopTracks))
	for i := range summary.TopTracks {
		trackIDs[i] = summary.TopTracks[i].Item.ID
	}
	trackStats, err := s.Repository.GetTrackStats(ctx, timeframe, trackIDs)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	for i := range summary.TopTracks {
		stats := trackStats[summary.TopTracks[i].Item.ID]
		summary.TopTracks[i].Item.TimeListened = stats.TimeListened
		summary.TopTracks[i].Item.ListenCount = stats.ListenCount
	}

	t1, t2 := db.TimeframeToTimeRange(timeframe)
	daycount := int(t2.Sub(t1).Hours() / 24)
	// bandaid
	if daycount == 0 {
		daycount = 1
	}

	tmp, err := s.Repository.CountTimeListened(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.MinutesListened = int(tmp) / 60
	summary.AvgMinutesPerDay = summary.MinutesListened / daycount
	tmp, err = s.Repository.CountListens(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.Plays = int(tmp)
	summary.AvgPlaysPerDay = float32(summary.Plays) / float32(daycount)
	tmp, err = s.Repository.CountTracks(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueTracks = int(tmp)
	tmp, err = s.Repository.CountAlbums(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueAlbums = int(tmp)
	tmp, err = s.Repository.CountArtists(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.UniqueArtists = int(tmp)
	tmp, err = s.Repository.CountNewTracks(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewTracks = int(tmp)
	tmp, err = s.Repository.CountNewAlbums(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewAlbums = int(tmp)
	tmp, err = s.Repository.CountNewArtists(ctx, timeframe)
	if err != nil {
		return nil, fmt.Errorf("GenerateSummary: %w", err)
	}
	summary.NewArtists = int(tmp)

	return summary, nil
}
