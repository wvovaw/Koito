package application

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
)

// StatsCacheKeyPrefix identifies every key StatsService writes to the cache.
// All cached stats responses share it so a history mutation can drop them together.
const StatsCacheKeyPrefix = "stats_"

const statsCacheTTL = 30 * time.Minute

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

type StatsDeps struct {
	Repository ports.StatsRepository
	Cache      ports.Cache
	Clock      ports.Clock
}

type StatsService struct {
	Repository ports.StatsRepository
	Cache      ports.Cache
	Clock      ports.Clock
	sf         singleflight.Group
}

func NewStatsService(deps StatsDeps) *StatsService {
	return &StatsService{
		Repository: deps.Repository,
		Cache:      deps.Cache,
		Clock:      deps.Clock,
	}
}

func statsCacheKey(query, timezone string) string {
	return fmt.Sprintf("%s%s_%s", StatsCacheKeyPrefix, query, timezone)
}

func invalidateStatsCache(cache ports.Cache) {
	if cache != nil {
		cache.DeletePrefix(StatsCacheKeyPrefix)
	}
}

// GetStats returns cached statistics for the query/timeframe, coalescing
// identical concurrent cache misses through the long-lived singleflight group.
func (s *StatsService) GetStats(ctx context.Context, query string, tf db.Timeframe) (*StatsResponse, error) {
	tzName := "UTC"
	if tf.Timezone != nil {
		tzName = tf.Timezone.String()
	}
	key := statsCacheKey(query, tzName)

	if cached, ok := s.getCached(key); ok {
		return cached, nil
	}

	val, err, _ := s.sf.Do(key, func() (any, error) {
		if cached, ok := s.getCached(key); ok {
			return cached, nil
		}
		resp, err := s.computeStats(ctx, tf)
		if err != nil {
			return nil, err
		}
		if s.Cache != nil {
			s.Cache.Set(key, resp, statsCacheTTL)
		}
		return resp, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(*StatsResponse), nil
}

func (s *StatsService) getCached(key string) (*StatsResponse, bool) {
	if s.Cache == nil {
		return nil, false
	}
	cached, ok := s.Cache.Get(key)
	if !ok {
		return nil, false
	}
	resp, ok := cached.(*StatsResponse)
	return resp, ok
}

func (s *StatsService) computeStats(ctx context.Context, tf db.Timeframe) (*StatsResponse, error) {
	listens, err := s.Repository.CountListens(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get listens: %w", err)
	}
	tracks, err := s.Repository.CountTracks(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks: %w", err)
	}
	albums, err := s.Repository.CountAlbums(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get albums: %w", err)
	}
	artists, err := s.Repository.CountArtists(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get artists: %w", err)
	}
	timeListenedS, err := s.Repository.CountTimeListened(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get time listened: %w", err)
	}
	activeDays, err := s.Repository.GetActiveDays(ctx, tf.Timezone)
	if err != nil {
		return nil, fmt.Errorf("failed to get active days: %w", err)
	}
	longestStreak, err := s.Repository.GetLongestListenStreak(ctx, db.ListenActivityOpts{Timezone: tf.Timezone})
	if err != nil {
		return nil, fmt.Errorf("failed to get longest streak: %w", err)
	}

	return &StatsResponse{
		ListenCount:     listens,
		TrackCount:      tracks,
		AlbumCount:      albums,
		ArtistCount:     artists,
		MinutesListened: timeListenedS / 60,
		DaysActive:      activeDays,
		AvgDailyPlays:   float32(listens) / float32(activeDays),
		TracksPerArtist: float32(tracks) / float32(artists),
		AlbumsPerArtist: float32(albums) / float32(artists),
		LongestStreak:   longestStreak,
	}, nil
}
