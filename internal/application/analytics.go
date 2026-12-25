package application

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

var (
	ErrInvalidCountry          = errors.New("invalid country")
	ErrInvalidResolutionReason = errors.New("invalid resolution reason")
	ErrInvalidNowPlayingCache  = errors.New("invalid now-playing cache value")
)

func nowPlayingCacheKey() string {
	return strconv.Itoa(int(models.SingleUserID))
}

type AnalyticsDeps struct {
	Repository    ports.StatsRepository
	Cache         ports.Cache
	Clock         ports.Clock
	BackfillState *ArtistResolutionBackfillState
}

type AnalyticsService struct {
	Repository    ports.StatsRepository
	Cache         ports.Cache
	Clock         ports.Clock
	BackfillState *ArtistResolutionBackfillState
}

func NewAnalyticsService(deps AnalyticsDeps) *AnalyticsService {
	state := deps.BackfillState
	if state == nil {
		state = NewArtistResolutionBackfillState()
	}
	return &AnalyticsService{
		Repository:    deps.Repository,
		Cache:         deps.Cache,
		Clock:         deps.Clock,
		BackfillState: state,
	}
}

func (s *AnalyticsService) GetTopArtists(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	return s.Repository.GetTopArtistsPaginated(ctx, opts)
}

func (s *AnalyticsService) GetTopAlbums(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error) {
	return s.Repository.GetTopAlbumsPaginated(ctx, opts)
}

func (s *AnalyticsService) GetTopTracks(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error) {
	return s.Repository.GetTopTracksPaginated(ctx, opts)
}

func (s *AnalyticsService) GetArtist(ctx context.Context, id int32) (*models.Artist, error) {
	return s.Repository.GetArtist(ctx, db.GetArtistOpts{ID: id})
}

func (s *AnalyticsService) GetArtistAliases(ctx context.Context, id int32) ([]models.Alias, error) {
	return s.Repository.GetAllArtistAliases(ctx, id)
}

func (s *AnalyticsService) GetArtistResolutionCandidates(ctx context.Context, id int32) ([]models.ArtistResolutionCandidate, *time.Time, error) {
	return s.Repository.GetArtistResolutionCandidates(ctx, id)
}

func (s *AnalyticsService) GetAlbum(ctx context.Context, id int32) (*models.Album, error) {
	return s.Repository.GetAlbum(ctx, db.GetAlbumOpts{ID: id})
}

func (s *AnalyticsService) GetAlbumAliases(ctx context.Context, id int32) ([]models.Alias, error) {
	return s.Repository.GetAllAlbumAliases(ctx, id)
}

func (s *AnalyticsService) GetArtistsForAlbum(ctx context.Context, albumID int32) ([]*models.Artist, error) {
	return s.Repository.GetArtistsForAlbum(ctx, albumID)
}

func (s *AnalyticsService) GetTrack(ctx context.Context, id int32) (*models.Track, error) {
	return s.Repository.GetTrack(ctx, db.GetTrackOpts{ID: id})
}

func (s *AnalyticsService) GetTrackAliases(ctx context.Context, id int32) ([]models.Alias, error) {
	return s.Repository.GetAllTrackAliases(ctx, id)
}

func (s *AnalyticsService) GetArtistsForTrack(ctx context.Context, trackID int32) ([]*models.Artist, error) {
	return s.Repository.GetArtistsForTrack(ctx, trackID)
}

func (s *AnalyticsService) GetArtistInterest(ctx context.Context, artistID int32, buckets int) ([]db.InterestBucket, error) {
	return s.Repository.GetInterest(ctx, db.GetInterestOpts{ArtistID: artistID, Buckets: buckets})
}

func (s *AnalyticsService) GetAlbumInterest(ctx context.Context, albumID int32, buckets int) ([]db.InterestBucket, error) {
	return s.Repository.GetInterest(ctx, db.GetInterestOpts{AlbumID: albumID, Buckets: buckets})
}

func (s *AnalyticsService) GetTrackInterest(ctx context.Context, trackID int32, buckets int) ([]db.InterestBucket, error) {
	return s.Repository.GetInterest(ctx, db.GetInterestOpts{TrackID: trackID, Buckets: buckets})
}

func (s *AnalyticsService) GetListens(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	return s.Repository.GetListensPaginated(ctx, opts)
}

func (s *AnalyticsService) FirstActivity(ctx context.Context) (time.Time, error) {
	unix, err := s.Repository.GetFirstListenUnix(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(unix, 0).UTC(), nil
}

type ArtistCountriesResponse struct {
	Countries          []db.ArtistCountryCount `json:"countries"`
	UnknownArtistCount int64                   `json:"unknown_artist_count"`
	PendingArtistCount int64                   `json:"pending_artist_count"`
	BackfillActive     bool                    `json:"country_backfill_active"`
}

func (s *AnalyticsService) GetArtistCountryCounts(ctx context.Context, tf db.Timeframe) (*ArtistCountriesResponse, error) {
	counts, unknown, err := s.Repository.GetArtistCountryCounts(ctx, tf)
	if err != nil {
		return nil, fmt.Errorf("failed to get artist countries: %w", err)
	}
	if counts == nil {
		counts = []db.ArtistCountryCount{}
	}
	pending, err := s.Repository.CountArtistsPendingResolution(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get artist countries: %w", err)
	}
	return &ArtistCountriesResponse{
		Countries:          counts,
		UnknownArtistCount: unknown,
		PendingArtistCount: pending,
		BackfillActive:     s.BackfillState.Running(),
	}, nil
}

func normalizeArtistCountry(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	country := strings.ToUpper(raw)
	valid := raw == db.ArtistCountryUnknown ||
		(len(country) == 2 && country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z')
	if !valid {
		return "", ErrInvalidCountry
	}
	if raw == db.ArtistCountryUnknown {
		return db.ArtistCountryUnknown, nil
	}
	return country, nil
}

func (s *AnalyticsService) GetArtistsByCountry(ctx context.Context, rawCountry string, opts db.GetItemsOpts, query string) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	country, err := normalizeArtistCountry(rawCountry)
	if err != nil {
		return nil, err
	}
	return s.Repository.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
		GetItemsOpts: opts,
		Country:      country,
		Query:        query,
	})
}

func normalizeArtistResolutionReason(raw string) (models.ArtistResolutionReason, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return "", nil
	}
	reason := models.ArtistResolutionReason(raw)
	if !models.IsValidArtistResolutionReason(reason) {
		return "", ErrInvalidResolutionReason
	}
	return reason, nil
}

func (s *AnalyticsService) GetUnresolvedArtists(ctx context.Context, opts db.GetItemsOpts, query, rawReason string) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	reason, err := normalizeArtistResolutionReason(rawReason)
	if err != nil {
		return nil, err
	}
	return s.Repository.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: opts,
		Query:        query,
		Reason:       reason,
	})
}

func (s *AnalyticsService) NowPlaying(ctx context.Context) (*models.Track, error) {
	if s.Cache == nil {
		return nil, nil
	}
	value, ok := s.Cache.Get(nowPlayingCacheKey())
	if !ok {
		return nil, nil
	}
	trackID, ok := value.(int32)
	if !ok {
		return nil, ErrInvalidNowPlayingCache
	}
	track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{ID: trackID})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch currently playing track from database: %w", err)
	}
	return track, nil
}

type SearchResults struct {
	Artists []*models.Artist `json:"artists"`
	Albums  []*models.Album  `json:"albums"`
	Tracks  []*models.Track  `json:"tracks"`
}

func (s *AnalyticsService) Search(ctx context.Context, q string) (*SearchResults, error) {
	var artists []*models.Artist
	var albums []*models.Album
	var tracks []*models.Track

	if strings.HasPrefix(q, "id:") {
		id, _ := strconv.Atoi(strings.TrimPrefix(q, "id:"))

		artist, _ := s.Repository.GetArtist(ctx, db.GetArtistOpts{ID: int32(id)})
		if artist != nil {
			artists = append(artists, artist)
		}
		album, _ := s.Repository.GetAlbum(ctx, db.GetAlbumOpts{ID: int32(id)})
		if album != nil {
			albums = append(albums, album)
		}
		track, _ := s.Repository.GetTrack(ctx, db.GetTrackOpts{ID: int32(id)})
		if track != nil {
			tracks = append(tracks, track)
		}
	} else {
		var err error
		artists, err = s.Repository.SearchArtists(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("failed to search in database: %w", err)
		}
		albums, err = s.Repository.SearchAlbums(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("failed to search in database: %w", err)
		}
		tracks, err = s.Repository.SearchTracks(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("failed to search in database: %w", err)
		}
	}

	return &SearchResults{
		Artists: artists,
		Albums:  albums,
		Tracks:  tracks,
	}, nil
}
