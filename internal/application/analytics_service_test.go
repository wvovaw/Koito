package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type fakeAnalyticsRepository struct {
	ports.StatsRepository

	topArtists     *db.PaginatedResponse[db.RankedItem[*models.Artist]]
	topArtistsErr  error
	topArtistsOpts *db.GetItemsOpts
	topAlbums      *db.PaginatedResponse[db.RankedItem[*models.Album]]
	topAlbumsErr   error
	topAlbumsOpts  *db.GetItemsOpts
	topTracks      *db.PaginatedResponse[db.RankedItem[*models.Track]]
	topTracksErr   error
	topTracksOpts  *db.GetItemsOpts

	artistStats     map[int32]db.ItemStats
	artistStatsErr  error
	artistStatsIDs  []int32
	albumStats      map[int32]db.ItemStats
	albumStatsErr   error
	albumStatsIDs   []int32
	trackStats      map[int32]db.ItemStats
	trackStatsErr   error
	trackStatsIDs   []int32
	statsTimeframe  *db.Timeframe
	statsTimeframes []db.Timeframe

	countTimeListened    int64
	countTimeListenedErr error
	countListens         int64
	countListensErr      error
	countTracks          int64
	countTracksErr       error
	countAlbums          int64
	countAlbumsErr       error
	countArtists         int64
	countArtistsErr      error
	countNewTracks       int64
	countNewTracksErr    error
	countNewAlbums       int64
	countNewAlbumsErr    error
	countNewArtists      int64
	countNewArtistsErr   error
	countTimeframe       *db.Timeframe
	countTimeframes      []db.Timeframe

	artist    *models.Artist
	artistErr error
	artistID  int32
	album     *models.Album
	albumErr  error
	albumID   int32
	track     *models.Track
	trackErr  error
	trackID   int32

	artistAliases    []models.Alias
	artistAliasesErr error
	artistAliasesID  int32
	albumAliases     []models.Alias
	albumAliasesErr  error
	albumAliasesID   int32
	trackAliases     []models.Alias
	trackAliasesErr  error
	trackAliasesID   int32
	albumArtists     []*models.Artist
	albumArtistsErr  error
	albumArtistsID   int32
	trackArtists     []*models.Artist
	trackArtistsErr  error
	trackArtistsID   int32

	interest     []db.InterestBucket
	interestErr  error
	interestOpts []db.GetInterestOpts

	countryCounts         []db.ArtistCountryCount
	countryUnknown        int64
	countryErr            error
	countryTimeframe      *db.Timeframe
	pending               int64
	pendingErr            error
	countryArtists        *db.PaginatedResponse[db.RankedItem[*models.Artist]]
	countryArtistsErr     error
	countryArtistsOpts    *db.GetArtistsByCountryOpts
	unresolvedArtists     *db.PaginatedResponse[db.RankedItem[*models.Artist]]
	unresolvedArtistsErr  error
	unresolvedArtistsOpts *db.GetUnresolvedArtistsOpts

	resolutionCandidates       []models.ArtistResolutionCandidate
	resolutionCandidatesAt     *time.Time
	resolutionCandidatesErr    error
	resolutionCandidatesArtist int32

	listens     *db.PaginatedResponse[*models.Listen]
	listensErr  error
	listensOpts *db.GetItemsOpts

	activity     []db.ListenActivityItem
	activityErr  error
	activityOpts []db.ListenActivityOpts
	streak       int
	streakErr    error
	streakOpts   []db.ListenActivityOpts
	firstUnix    int64
	firstErr     error

	searchArtists    []*models.Artist
	searchArtistsErr error
	searchAlbums     []*models.Album
	searchAlbumsErr  error
	searchTracks     []*models.Track
	searchTracksErr  error
	searchQuery      string
}

func (r *fakeAnalyticsRepository) GetTopArtistsPaginated(_ context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	r.topArtistsOpts = &opts
	return r.topArtists, r.topArtistsErr
}

func (r *fakeAnalyticsRepository) GetTopAlbumsPaginated(_ context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error) {
	r.topAlbumsOpts = &opts
	return r.topAlbums, r.topAlbumsErr
}

func (r *fakeAnalyticsRepository) GetTopTracksPaginated(_ context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error) {
	r.topTracksOpts = &opts
	return r.topTracks, r.topTracksErr
}

func (r *fakeAnalyticsRepository) GetArtistStats(_ context.Context, tf db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	r.statsTimeframe = &tf
	r.statsTimeframes = append(r.statsTimeframes, tf)
	r.artistStatsIDs = append([]int32(nil), ids...)
	return r.artistStats, r.artistStatsErr
}

func (r *fakeAnalyticsRepository) GetAlbumStats(_ context.Context, tf db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	r.statsTimeframe = &tf
	r.statsTimeframes = append(r.statsTimeframes, tf)
	r.albumStatsIDs = append([]int32(nil), ids...)
	return r.albumStats, r.albumStatsErr
}

func (r *fakeAnalyticsRepository) GetTrackStats(_ context.Context, tf db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	r.statsTimeframe = &tf
	r.statsTimeframes = append(r.statsTimeframes, tf)
	r.trackStatsIDs = append([]int32(nil), ids...)
	return r.trackStats, r.trackStatsErr
}

func (r *fakeAnalyticsRepository) CountTimeListened(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countTimeListened, r.countTimeListenedErr
}

func (r *fakeAnalyticsRepository) CountListens(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countListens, r.countListensErr
}

func (r *fakeAnalyticsRepository) CountTracks(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countTracks, r.countTracksErr
}

func (r *fakeAnalyticsRepository) CountAlbums(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countAlbums, r.countAlbumsErr
}

func (r *fakeAnalyticsRepository) CountArtists(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countArtists, r.countArtistsErr
}

func (r *fakeAnalyticsRepository) CountNewTracks(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countNewTracks, r.countNewTracksErr
}

func (r *fakeAnalyticsRepository) CountNewAlbums(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countNewAlbums, r.countNewAlbumsErr
}

func (r *fakeAnalyticsRepository) CountNewArtists(_ context.Context, tf db.Timeframe) (int64, error) {
	r.countTimeframe = &tf
	r.countTimeframes = append(r.countTimeframes, tf)
	return r.countNewArtists, r.countNewArtistsErr
}

func (r *fakeAnalyticsRepository) GetArtist(_ context.Context, opts db.GetArtistOpts) (*models.Artist, error) {
	r.artistID = opts.ID
	return r.artist, r.artistErr
}

func (r *fakeAnalyticsRepository) GetAllArtistAliases(_ context.Context, id int32) ([]models.Alias, error) {
	r.artistAliasesID = id
	return r.artistAliases, r.artistAliasesErr
}

func (r *fakeAnalyticsRepository) GetAlbum(_ context.Context, opts db.GetAlbumOpts) (*models.Album, error) {
	r.albumID = opts.ID
	return r.album, r.albumErr
}

func (r *fakeAnalyticsRepository) GetAllAlbumAliases(_ context.Context, id int32) ([]models.Alias, error) {
	r.albumAliasesID = id
	return r.albumAliases, r.albumAliasesErr
}

func (r *fakeAnalyticsRepository) GetArtistsForAlbum(_ context.Context, id int32) ([]*models.Artist, error) {
	r.albumArtistsID = id
	return r.albumArtists, r.albumArtistsErr
}

func (r *fakeAnalyticsRepository) GetTrack(_ context.Context, opts db.GetTrackOpts) (*models.Track, error) {
	r.trackID = opts.ID
	return r.track, r.trackErr
}

func (r *fakeAnalyticsRepository) GetAllTrackAliases(_ context.Context, id int32) ([]models.Alias, error) {
	r.trackAliasesID = id
	return r.trackAliases, r.trackAliasesErr
}

func (r *fakeAnalyticsRepository) GetArtistsForTrack(_ context.Context, id int32) ([]*models.Artist, error) {
	r.trackArtistsID = id
	return r.trackArtists, r.trackArtistsErr
}

func (r *fakeAnalyticsRepository) GetInterest(_ context.Context, opts db.GetInterestOpts) ([]db.InterestBucket, error) {
	r.interestOpts = append(r.interestOpts, opts)
	return r.interest, r.interestErr
}

func (r *fakeAnalyticsRepository) GetArtistCountryCounts(_ context.Context, tf db.Timeframe) ([]db.ArtistCountryCount, int64, error) {
	r.countryTimeframe = &tf
	return r.countryCounts, r.countryUnknown, r.countryErr
}

func (r *fakeAnalyticsRepository) CountArtistsPendingResolution(context.Context) (int64, error) {
	return r.pending, r.pendingErr
}

func (r *fakeAnalyticsRepository) GetArtistsByCountryPaginated(_ context.Context, opts db.GetArtistsByCountryOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	r.countryArtistsOpts = &opts
	return r.countryArtists, r.countryArtistsErr
}

func (r *fakeAnalyticsRepository) GetUnresolvedArtistsPaginated(_ context.Context, opts db.GetUnresolvedArtistsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	r.unresolvedArtistsOpts = &opts
	return r.unresolvedArtists, r.unresolvedArtistsErr
}

func (r *fakeAnalyticsRepository) GetArtistResolutionCandidates(_ context.Context, artistID int32) ([]models.ArtistResolutionCandidate, *time.Time, error) {
	r.resolutionCandidatesArtist = artistID
	return r.resolutionCandidates, r.resolutionCandidatesAt, r.resolutionCandidatesErr
}

func (r *fakeAnalyticsRepository) GetListensPaginated(_ context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	r.listensOpts = &opts
	return r.listens, r.listensErr
}

func (r *fakeAnalyticsRepository) GetListenActivity(_ context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error) {
	r.activityOpts = append(r.activityOpts, opts)
	return r.activity, r.activityErr
}

func (r *fakeAnalyticsRepository) GetListenStreak(_ context.Context, opts db.ListenActivityOpts) (int, error) {
	r.streakOpts = append(r.streakOpts, opts)
	return r.streak, r.streakErr
}

func (r *fakeAnalyticsRepository) GetFirstListenUnix(context.Context) (int64, error) {
	return r.firstUnix, r.firstErr
}

func (r *fakeAnalyticsRepository) SearchArtists(_ context.Context, q string) ([]*models.Artist, error) {
	r.searchQuery = q
	return r.searchArtists, r.searchArtistsErr
}

func (r *fakeAnalyticsRepository) SearchAlbums(_ context.Context, q string) ([]*models.Album, error) {
	r.searchQuery = q
	return r.searchAlbums, r.searchAlbumsErr
}

func (r *fakeAnalyticsRepository) SearchTracks(_ context.Context, q string) ([]*models.Track, error) {
	r.searchQuery = q
	return r.searchTracks, r.searchTracksErr
}

func newAnalyticsForTest(repo ports.StatsRepository, cache ports.Cache, state *application.ArtistResolutionBackfillState) *application.AnalyticsService {
	return application.NewAnalyticsService(application.AnalyticsDeps{
		Repository:    repo,
		Cache:         cache,
		BackfillState: state,
	})
}

func TestAnalyticsServiceTopReads(t *testing.T) {
	opts := db.GetItemsOpts{Limit: 5, Page: 2, Timeframe: db.Timeframe{Period: db.PeriodDay}}

	t.Run("artists", func(t *testing.T) {
		want := &db.PaginatedResponse[db.RankedItem[*models.Artist]]{TotalCount: 3}
		repo := &fakeAnalyticsRepository{topArtists: want}
		got, err := newAnalyticsForTest(repo, nil, nil).GetTopArtists(context.Background(), opts)
		require.NoError(t, err)
		assert.Same(t, want, got)
		require.NotNil(t, repo.topArtistsOpts)
		assert.Equal(t, opts, *repo.topArtistsOpts)
	})

	t.Run("albums", func(t *testing.T) {
		want := &db.PaginatedResponse[db.RankedItem[*models.Album]]{TotalCount: 2}
		repo := &fakeAnalyticsRepository{topAlbums: want}
		got, err := newAnalyticsForTest(repo, nil, nil).GetTopAlbums(context.Background(), opts)
		require.NoError(t, err)
		assert.Same(t, want, got)
		assert.Equal(t, opts, *repo.topAlbumsOpts)
	})

	t.Run("tracks", func(t *testing.T) {
		want := &db.PaginatedResponse[db.RankedItem[*models.Track]]{TotalCount: 1}
		repo := &fakeAnalyticsRepository{topTracks: want}
		got, err := newAnalyticsForTest(repo, nil, nil).GetTopTracks(context.Background(), opts)
		require.NoError(t, err)
		assert.Same(t, want, got)
		assert.Equal(t, opts, *repo.topTracksOpts)
	})

	t.Run("errors propagate", func(t *testing.T) {
		wantErr := errors.New("boom")
		repo := &fakeAnalyticsRepository{topArtistsErr: wantErr, topAlbumsErr: wantErr, topTracksErr: wantErr}
		svc := newAnalyticsForTest(repo, nil, nil)
		_, err := svc.GetTopArtists(context.Background(), opts)
		assert.ErrorIs(t, err, wantErr)
		_, err = svc.GetTopAlbums(context.Background(), opts)
		assert.ErrorIs(t, err, wantErr)
		_, err = svc.GetTopTracks(context.Background(), opts)
		assert.ErrorIs(t, err, wantErr)
	})
}

func TestAnalyticsServiceItemReads(t *testing.T) {
	ctx := context.Background()
	repo := &fakeAnalyticsRepository{
		artist:        &models.Artist{ID: 1},
		album:         &models.Album{ID: 2},
		track:         &models.Track{ID: 3},
		artistAliases: []models.Alias{{Alias: "a"}},
		albumAliases:  []models.Alias{{Alias: "b"}},
		trackAliases:  []models.Alias{{Alias: "c"}},
		albumArtists:  []*models.Artist{{ID: 1}},
		trackArtists:  []*models.Artist{{ID: 1}},
	}
	svc := newAnalyticsForTest(repo, nil, nil)

	artist, err := svc.GetArtist(ctx, 11)
	require.NoError(t, err)
	assert.Same(t, repo.artist, artist)
	assert.Equal(t, int32(11), repo.artistID)

	artistAliases, err := svc.GetArtistAliases(ctx, 12)
	require.NoError(t, err)
	assert.Equal(t, repo.artistAliases, artistAliases)
	assert.Equal(t, int32(12), repo.artistAliasesID)

	album, err := svc.GetAlbum(ctx, 13)
	require.NoError(t, err)
	assert.Same(t, repo.album, album)
	assert.Equal(t, int32(13), repo.albumID)

	albumAliases, err := svc.GetAlbumAliases(ctx, 14)
	require.NoError(t, err)
	assert.Equal(t, repo.albumAliases, albumAliases)
	assert.Equal(t, int32(14), repo.albumAliasesID)

	albumArtists, err := svc.GetArtistsForAlbum(ctx, 15)
	require.NoError(t, err)
	assert.Equal(t, repo.albumArtists, albumArtists)
	assert.Equal(t, int32(15), repo.albumArtistsID)

	track, err := svc.GetTrack(ctx, 16)
	require.NoError(t, err)
	assert.Same(t, repo.track, track)
	assert.Equal(t, int32(16), repo.trackID)

	trackAliases, err := svc.GetTrackAliases(ctx, 17)
	require.NoError(t, err)
	assert.Equal(t, repo.trackAliases, trackAliases)
	assert.Equal(t, int32(17), repo.trackAliasesID)

	trackArtists, err := svc.GetArtistsForTrack(ctx, 18)
	require.NoError(t, err)
	assert.Equal(t, repo.trackArtists, trackArtists)
	assert.Equal(t, int32(18), repo.trackArtistsID)

	wantErr := errors.New("db down")
	failing := &fakeAnalyticsRepository{
		artistErr: wantErr, albumErr: wantErr, trackErr: wantErr,
		artistAliasesErr: wantErr, albumAliasesErr: wantErr, trackAliasesErr: wantErr,
		albumArtistsErr: wantErr, trackArtistsErr: wantErr,
	}
	failingSvc := newAnalyticsForTest(failing, nil, nil)
	_, err = failingSvc.GetArtist(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetArtistAliases(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetAlbum(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetAlbumAliases(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetArtistsForAlbum(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetTrack(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetTrackAliases(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
	_, err = failingSvc.GetArtistsForTrack(ctx, 1)
	assert.ErrorIs(t, err, wantErr)
}

func TestAnalyticsServiceArtistResolutionCandidates(t *testing.T) {
	ctx := context.Background()
	fetchedAt := time.Unix(1760000000, 0).UTC()
	candidates := []models.ArtistResolutionCandidate{{
		MbzID: uuid.MustParse("c7bee23e-f9bb-4dee-b1e3-5d49f81cde11"),
		Name:  "Motorama",
		Score: 100,
	}}
	repo := &fakeAnalyticsRepository{
		resolutionCandidates:   candidates,
		resolutionCandidatesAt: &fetchedAt,
	}
	svc := newAnalyticsForTest(repo, nil, nil)

	got, gotFetchedAt, err := svc.GetArtistResolutionCandidates(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, candidates, got)
	require.NotNil(t, gotFetchedAt)
	assert.Equal(t, fetchedAt, *gotFetchedAt)
	assert.Equal(t, int32(42), repo.resolutionCandidatesArtist)

	repo.resolutionCandidates = []models.ArtistResolutionCandidate{}
	repo.resolutionCandidatesAt = nil
	got, gotFetchedAt, err = svc.GetArtistResolutionCandidates(ctx, 43)
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
	assert.Nil(t, gotFetchedAt)
	assert.Equal(t, int32(43), repo.resolutionCandidatesArtist)

	repo.resolutionCandidatesErr = fmt.Errorf("lookup candidates: %w", db.ErrNotFound)
	_, _, err = svc.GetArtistResolutionCandidates(ctx, 44)
	assert.ErrorIs(t, err, application.ErrNotFound)

	boom := errors.New("db down")
	repo.resolutionCandidatesErr = fmt.Errorf("lookup candidates: %w", boom)
	_, _, err = svc.GetArtistResolutionCandidates(ctx, 45)
	assert.ErrorIs(t, err, boom)
}

func TestAnalyticsServiceInterest(t *testing.T) {
	ctx := context.Background()
	repo := &fakeAnalyticsRepository{interest: []db.InterestBucket{{ListenCount: 3}}}
	svc := newAnalyticsForTest(repo, nil, nil)

	got, err := svc.GetArtistInterest(ctx, 1, 12)
	require.NoError(t, err)
	assert.Equal(t, repo.interest, got)
	got, err = svc.GetAlbumInterest(ctx, 2, 6)
	require.NoError(t, err)
	assert.Equal(t, repo.interest, got)
	got, err = svc.GetTrackInterest(ctx, 3, 4)
	require.NoError(t, err)
	assert.Equal(t, repo.interest, got)
	assert.Equal(t, []db.GetInterestOpts{
		{ArtistID: 1, Buckets: 12},
		{AlbumID: 2, Buckets: 6},
		{TrackID: 3, Buckets: 4},
	}, repo.interestOpts)

	wantErr := errors.New("interest failed")
	repo.interestErr = wantErr
	_, err = svc.GetArtistInterest(ctx, 1, 12)
	assert.ErrorIs(t, err, wantErr)
}

func TestAnalyticsServiceSummary(t *testing.T) {
	ctx := context.Background()
	from := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(48 * time.Hour)
	tf := db.Timeframe{FromUnix: from.Unix(), ToUnix: to.Unix(), Timezone: time.UTC}

	repo := &fakeAnalyticsRepository{
		topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{Items: []db.RankedItem[*models.Artist]{
			{Item: &models.Artist{ID: 1, ListenCount: 99, TimeListened: 999}, Rank: 1},
		}},
		topAlbums: &db.PaginatedResponse[db.RankedItem[*models.Album]]{Items: []db.RankedItem[*models.Album]{
			{Item: &models.Album{ID: 2, ListenCount: 99, TimeListened: 999}, Rank: 1},
		}},
		topTracks: &db.PaginatedResponse[db.RankedItem[*models.Track]]{Items: []db.RankedItem[*models.Track]{
			{Item: &models.Track{ID: 3, ListenCount: 99, TimeListened: 999}, Rank: 1},
		}},
		artistStats:       map[int32]db.ItemStats{1: {ListenCount: 3, TimeListened: 120}},
		albumStats:        map[int32]db.ItemStats{2: {ListenCount: 3, TimeListened: 120}},
		trackStats:        map[int32]db.ItemStats{3: {ListenCount: 3, TimeListened: 120}},
		countTimeListened: 300,
		countListens:      10,
		countTracks:       4,
		countAlbums:       3,
		countArtists:      2,
		countNewTracks:    1,
		countNewAlbums:    2,
		countNewArtists:   3,
	}
	svc := newAnalyticsForTest(repo, nil, nil)

	summary, err := svc.GenerateSummary(ctx, tf)
	require.NoError(t, err)
	require.NotNil(t, summary)
	assert.Equal(t, int64(120), summary.TopArtists[0].Item.TimeListened)
	assert.Equal(t, int64(3), summary.TopArtists[0].Item.ListenCount)
	assert.Equal(t, int64(120), summary.TopAlbums[0].Item.TimeListened)
	assert.Equal(t, int64(3), summary.TopAlbums[0].Item.ListenCount)
	assert.Equal(t, int64(120), summary.TopTracks[0].Item.TimeListened)
	assert.Equal(t, int64(3), summary.TopTracks[0].Item.ListenCount)
	assert.Equal(t, 5, summary.MinutesListened)
	assert.Equal(t, 2, summary.AvgMinutesPerDay)
	assert.Equal(t, 10, summary.Plays)
	assert.Equal(t, float32(5), summary.AvgPlaysPerDay)
	assert.Equal(t, 4, summary.UniqueTracks)
	assert.Equal(t, 3, summary.UniqueAlbums)
	assert.Equal(t, 2, summary.UniqueArtists)
	assert.Equal(t, 1, summary.NewTracks)
	assert.Equal(t, 2, summary.NewAlbums)
	assert.Equal(t, 3, summary.NewArtists)
	assert.Equal(t, 1, repo.topArtistsOpts.Page)
	assert.Equal(t, 5, repo.topArtistsOpts.Limit)
	assert.Equal(t, 5, repo.topAlbumsOpts.Limit)
	assert.Equal(t, 5, repo.topTracksOpts.Limit)
	assert.Equal(t, []int32{1}, repo.artistStatsIDs)
	assert.Equal(t, []int32{2}, repo.albumStatsIDs)
	assert.Equal(t, []int32{3}, repo.trackStatsIDs)
	require.NotNil(t, repo.statsTimeframe)
	assert.Equal(t, tf, *repo.statsTimeframe)

	t.Run("zero-day timeframe uses one day", func(t *testing.T) {
		zeroRepo := &fakeAnalyticsRepository{
			topArtists:        &db.PaginatedResponse[db.RankedItem[*models.Artist]]{},
			topAlbums:         &db.PaginatedResponse[db.RankedItem[*models.Album]]{},
			topTracks:         &db.PaginatedResponse[db.RankedItem[*models.Track]]{},
			countListens:      4,
			countTimeListened: 120,
		}
		s, err := newAnalyticsForTest(zeroRepo, nil, nil).GenerateSummary(ctx, db.Timeframe{})
		require.NoError(t, err)
		assert.Equal(t, 2, s.MinutesListened)
		assert.Equal(t, 2, s.AvgMinutesPerDay)
		assert.Equal(t, float32(4), s.AvgPlaysPerDay)
	})

	t.Run("errors propagate", func(t *testing.T) {
		wantErr := errors.New("boom")
		emptySummaryRepo := func() *fakeAnalyticsRepository {
			return &fakeAnalyticsRepository{
				topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{},
				topAlbums:  &db.PaginatedResponse[db.RankedItem[*models.Album]]{},
				topTracks:  &db.PaginatedResponse[db.RankedItem[*models.Track]]{},
			}
		}
		topErrors := []*fakeAnalyticsRepository{
			{topArtistsErr: wantErr},
			{topAlbumsErr: wantErr},
			{topTracksErr: wantErr},
			{
				topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
					Items: []db.RankedItem[*models.Artist]{{Item: &models.Artist{ID: 1}}},
				},
				artistStatsErr: wantErr,
			},
			{
				topAlbums: &db.PaginatedResponse[db.RankedItem[*models.Album]]{
					Items: []db.RankedItem[*models.Album]{{Item: &models.Album{ID: 2}}},
				},
				albumStatsErr: wantErr,
			},
			{
				topTracks: &db.PaginatedResponse[db.RankedItem[*models.Track]]{
					Items: []db.RankedItem[*models.Track]{{Item: &models.Track{ID: 3}}},
				},
				trackStatsErr: wantErr,
			},
			{countTimeListenedErr: wantErr},
			{countListensErr: wantErr},
			{countTracksErr: wantErr},
			{countAlbumsErr: wantErr},
			{countArtistsErr: wantErr},
			{countNewTracksErr: wantErr},
			{countNewAlbumsErr: wantErr},
			{countNewArtistsErr: wantErr},
		}
		for i, repo := range topErrors {
			if repo.topArtists == nil && repo.topArtistsErr == nil {
				repo.topArtists = emptySummaryRepo().topArtists
			}
			if repo.topAlbums == nil && repo.topAlbumsErr == nil {
				repo.topAlbums = emptySummaryRepo().topAlbums
			}
			if repo.topTracks == nil && repo.topTracksErr == nil {
				repo.topTracks = emptySummaryRepo().topTracks
			}
			_, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, tf)
			require.Error(t, err, "case %d", i)
			assert.ErrorIs(t, err, wantErr, "case %d", i)
			assert.Contains(t, err.Error(), "GenerateSummary", "case %d", i)
		}
	})
}

type summaryContextKey struct{}

type contextCheckingSummaryRepo struct {
	*fakeAnalyticsRepository
	ctxSeen context.Context
}

func (r *contextCheckingSummaryRepo) GetTopArtistsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	r.ctxSeen = ctx
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r.fakeAnalyticsRepository.GetTopArtistsPaginated(ctx, opts)
}

func newEmptySummaryRepo() *fakeAnalyticsRepository {
	return &fakeAnalyticsRepository{
		topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{},
		topAlbums:  &db.PaginatedResponse[db.RankedItem[*models.Album]]{},
		topTracks:  &db.PaginatedResponse[db.RankedItem[*models.Track]]{},
	}
}

func TestAnalyticsServiceSummaryEmptyLimitsAndTimeframes(t *testing.T) {
	ctx := context.Background()

	t.Run("empty data returns zero summary", func(t *testing.T) {
		repo := newEmptySummaryRepo()
		summary, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, db.Timeframe{Period: db.PeriodWeek})
		require.NoError(t, err)
		require.NotNil(t, summary)
		assert.Empty(t, summary.TopArtists)
		assert.Empty(t, summary.TopAlbums)
		assert.Empty(t, summary.TopTracks)
		assert.Zero(t, summary.MinutesListened)
		assert.Zero(t, summary.AvgMinutesPerDay)
		assert.Zero(t, summary.Plays)
		assert.Zero(t, summary.AvgPlaysPerDay)
		assert.Zero(t, summary.UniqueTracks)
		assert.Zero(t, summary.UniqueAlbums)
		assert.Zero(t, summary.UniqueArtists)
		assert.Zero(t, summary.NewTracks)
		assert.Zero(t, summary.NewAlbums)
		assert.Zero(t, summary.NewArtists)
		assert.Empty(t, repo.artistStatsIDs)
		assert.Empty(t, repo.albumStatsIDs)
		assert.Empty(t, repo.trackStatsIDs)
	})

	t.Run("passes timeframe and top-five limit to every query", func(t *testing.T) {
		timeframes := []db.Timeframe{
			{Period: db.PeriodDay, Timezone: time.UTC},
			{Period: db.PeriodWeek, Timezone: time.UTC},
			{Period: db.PeriodMonth, Timezone: time.UTC},
			{Period: db.PeriodYear, Timezone: time.UTC},
			{Period: db.PeriodAllTime, Timezone: time.UTC},
			{From: time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC), Timezone: time.UTC},
		}
		for _, tf := range timeframes {
			t.Run(fmt.Sprintf("%s-%d-%d", tf.Period, tf.From.Unix(), tf.To.Unix()), func(t *testing.T) {
				repo := newEmptySummaryRepo()
				_, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, tf)
				require.NoError(t, err)

				for _, opts := range []*db.GetItemsOpts{repo.topArtistsOpts, repo.topAlbumsOpts, repo.topTracksOpts} {
					require.NotNil(t, opts)
					assert.Equal(t, 1, opts.Page)
					assert.Equal(t, 5, opts.Limit)
					assert.Equal(t, tf, opts.Timeframe)
				}
				require.Len(t, repo.statsTimeframes, 3)
				for i, got := range repo.statsTimeframes {
					assert.Equal(t, tf, got, "stats query %d", i)
				}
				require.Len(t, repo.countTimeframes, 8)
				for i, got := range repo.countTimeframes {
					assert.Equal(t, tf, got, "count query %d", i)
				}
			})
		}
	})

	t.Run("multiple top items batch stats and missing stats become zero", func(t *testing.T) {
		repo := &fakeAnalyticsRepository{
			topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{Items: []db.RankedItem[*models.Artist]{
				{Item: &models.Artist{ID: 1, ListenCount: 99, TimeListened: 999}, Rank: 1},
				{Item: &models.Artist{ID: 2, ListenCount: 98, TimeListened: 998}, Rank: 2},
			}},
			topAlbums: &db.PaginatedResponse[db.RankedItem[*models.Album]]{Items: []db.RankedItem[*models.Album]{
				{Item: &models.Album{ID: 3, ListenCount: 99, TimeListened: 999}, Rank: 1},
				{Item: &models.Album{ID: 4, ListenCount: 98, TimeListened: 998}, Rank: 2},
			}},
			topTracks: &db.PaginatedResponse[db.RankedItem[*models.Track]]{Items: []db.RankedItem[*models.Track]{
				{Item: &models.Track{ID: 5, ListenCount: 99, TimeListened: 999}, Rank: 1},
				{Item: &models.Track{ID: 6, ListenCount: 98, TimeListened: 998}, Rank: 2},
			}},
			artistStats: map[int32]db.ItemStats{1: {ListenCount: 3, TimeListened: 120}},
			albumStats:  map[int32]db.ItemStats{3: {ListenCount: 4, TimeListened: 240}},
			trackStats:  map[int32]db.ItemStats{5: {ListenCount: 5, TimeListened: 300}},
		}
		summary, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, db.Timeframe{Period: db.PeriodAllTime})
		require.NoError(t, err)

		assert.Equal(t, []int32{1, 2}, repo.artistStatsIDs)
		assert.Equal(t, []int32{3, 4}, repo.albumStatsIDs)
		assert.Equal(t, []int32{5, 6}, repo.trackStatsIDs)

		assert.Equal(t, int64(3), summary.TopArtists[0].Item.ListenCount)
		assert.Equal(t, int64(120), summary.TopArtists[0].Item.TimeListened)
		assert.Zero(t, summary.TopArtists[1].Item.ListenCount)
		assert.Zero(t, summary.TopArtists[1].Item.TimeListened)
		assert.Equal(t, int64(4), summary.TopAlbums[0].Item.ListenCount)
		assert.Equal(t, int64(240), summary.TopAlbums[0].Item.TimeListened)
		assert.Zero(t, summary.TopAlbums[1].Item.ListenCount)
		assert.Zero(t, summary.TopAlbums[1].Item.TimeListened)
		assert.Equal(t, int64(5), summary.TopTracks[0].Item.ListenCount)
		assert.Equal(t, int64(300), summary.TopTracks[0].Item.TimeListened)
		assert.Zero(t, summary.TopTracks[1].Item.ListenCount)
		assert.Zero(t, summary.TopTracks[1].Item.TimeListened)
	})

	t.Run("averages use whole days and preserve wrapped store errors", func(t *testing.T) {
		from := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		to := from.AddDate(0, 0, 7)
		repo := newEmptySummaryRepo()
		repo.countTimeListened = 14 * 60
		repo.countListens = 21
		summary, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, db.Timeframe{From: from, To: to, Timezone: time.UTC})
		require.NoError(t, err)
		assert.Equal(t, 14, summary.MinutesListened)
		assert.Equal(t, 2, summary.AvgMinutesPerDay)
		assert.Equal(t, 21, summary.Plays)
		assert.Equal(t, float32(3), summary.AvgPlaysPerDay)

		errRepo := newEmptySummaryRepo()
		errRepo.topAlbumsErr = fmt.Errorf("albums store: %w", db.ErrNotFound)
		_, err = newAnalyticsForTest(errRepo, nil, nil).GenerateSummary(ctx, db.Timeframe{})
		require.Error(t, err)
		assert.ErrorIs(t, err, application.ErrNotFound)
		assert.Contains(t, err.Error(), "GenerateSummary")
	})
}

func TestAnalyticsServiceSummaryContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), summaryContextKey{}, "request-marker")
	repo := &contextCheckingSummaryRepo{fakeAnalyticsRepository: newEmptySummaryRepo()}

	_, err := newAnalyticsForTest(repo, nil, nil).GenerateSummary(ctx, db.Timeframe{})
	require.NoError(t, err)
	assert.Equal(t, "request-marker", repo.ctxSeen.Value(summaryContextKey{}))

	canceled, cancel := context.WithCancel(context.WithValue(context.Background(), summaryContextKey{}, "canceled-marker"))
	cancel()
	_, err = newAnalyticsForTest(repo, nil, nil).GenerateSummary(canceled, db.Timeframe{})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, err.Error(), "GenerateSummary")
	assert.Equal(t, "canceled-marker", repo.ctxSeen.Value(summaryContextKey{}))

	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	_, err = newAnalyticsForTest(repo, nil, nil).GenerateSummary(expired, db.Timeframe{})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "GenerateSummary")
}

func TestAnalyticsServiceListenActivity(t *testing.T) {
	ctx := context.Background()
	utc := time.UTC
	repo := &fakeAnalyticsRepository{
		activity: []db.ListenActivityItem{
			{Start: time.Date(2024, 1, 1, 10, 0, 0, 0, utc), Listens: 2},
			{Start: time.Date(2024, 1, 2, 1, 0, 0, 0, utc), Listens: 1},
			{Start: time.Date(2024, 1, 1, 23, 0, 0, 0, utc), Listens: 3},
		},
		streak: 7,
	}
	svc := newAnalyticsForTest(repo, nil, nil)

	opts := db.ListenActivityOpts{Step: db.StepDay, Year: 2024, Month: 1, Timezone: utc}
	resp, err := svc.GetListenActivity(ctx, opts)
	require.NoError(t, err)
	require.Len(t, resp.Activity, 31)
	assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, utc), resp.Activity[0].Start)
	assert.Equal(t, int64(5), resp.Activity[0].Listens)
	assert.Equal(t, int64(1), resp.Activity[1].Listens)
	assert.Equal(t, int64(0), resp.Activity[2].Listens)
	assert.Equal(t, 7, resp.Streak)
	assert.Equal(t, []db.ListenActivityOpts{opts}, repo.activityOpts)
	assert.Equal(t, []db.ListenActivityOpts{opts}, repo.streakOpts)

	t.Run("week buckets normalize to monday", func(t *testing.T) {
		weekRepo := &fakeAnalyticsRepository{
			activity: []db.ListenActivityItem{
				{Start: time.Date(2024, 1, 3, 12, 0, 0, 0, utc), Listens: 4},
			},
			streak: 1,
		}
		weekOpts := db.ListenActivityOpts{Step: db.StepWeek, Year: 2024, Month: 1, Timezone: utc}
		got, err := newAnalyticsForTest(weekRepo, nil, nil).GetListenActivity(ctx, weekOpts)
		require.NoError(t, err)
		require.Len(t, got.Activity, 5)
		assert.Equal(t, time.Date(2024, 1, 1, 0, 0, 0, 0, utc), got.Activity[0].Start)
		assert.Equal(t, int64(4), got.Activity[0].Listens)
	})

	t.Run("errors distinguish activity and streak", func(t *testing.T) {
		wantErr := errors.New("boom")
		activityErrRepo := &fakeAnalyticsRepository{activityErr: wantErr}
		_, err := newAnalyticsForTest(activityErrRepo, nil, nil).GetListenActivity(ctx, opts)
		require.Error(t, err)
		assert.ErrorIs(t, err, application.ErrListenActivity)
		assert.ErrorIs(t, err, wantErr)

		streakErrRepo := &fakeAnalyticsRepository{streakErr: wantErr}
		_, err = newAnalyticsForTest(streakErrRepo, nil, nil).GetListenActivity(ctx, opts)
		require.Error(t, err)
		assert.ErrorIs(t, err, application.ErrListenStreak)
		assert.ErrorIs(t, err, wantErr)
	})
}

func TestAnalyticsServiceCountries(t *testing.T) {
	ctx := context.Background()
	state := application.NewArtistResolutionBackfillState()
	repo := &fakeAnalyticsRepository{countryUnknown: 2, pending: 1}
	svc := newAnalyticsForTest(repo, nil, state)

	tf := db.Timeframe{Period: db.PeriodAllTime, Timezone: time.UTC}
	resp, err := svc.GetArtistCountryCounts(ctx, tf)
	require.NoError(t, err)
	require.NotNil(t, resp.Countries)
	assert.Empty(t, resp.Countries)
	assert.Equal(t, int64(2), resp.UnknownArtistCount)
	assert.Equal(t, int64(1), resp.PendingArtistCount)
	assert.False(t, resp.BackfillActive)
	require.NotNil(t, repo.countryTimeframe)
	assert.Equal(t, tf, *repo.countryTimeframe)

	repo.countryCounts = []db.ArtistCountryCount{{Country: "GB", ArtistCount: 3}}
	resp, err = svc.GetArtistCountryCounts(ctx, tf)
	require.NoError(t, err)
	assert.Equal(t, repo.countryCounts, resp.Countries)

	t.Run("country normalization and validation", func(t *testing.T) {
		want := &db.PaginatedResponse[db.RankedItem[*models.Artist]]{TotalCount: 1}
		repo := &fakeAnalyticsRepository{countryArtists: want}
		svc := newAnalyticsForTest(repo, nil, nil)
		opts := db.GetItemsOpts{Limit: 10, Page: 2}

		got, err := svc.GetArtistsByCountry(ctx, " gb ", opts, "alp")
		require.NoError(t, err)
		assert.Same(t, want, got)
		require.NotNil(t, repo.countryArtistsOpts)
		assert.Equal(t, "GB", repo.countryArtistsOpts.Country)
		assert.Equal(t, "alp", repo.countryArtistsOpts.Query)
		assert.Equal(t, opts, repo.countryArtistsOpts.GetItemsOpts)

		_, err = svc.GetArtistsByCountry(ctx, "UNKNOWN", opts, "")
		require.NoError(t, err)
		assert.Equal(t, db.ArtistCountryUnknown, repo.countryArtistsOpts.Country)

		for _, bad := range []string{"abc", "zz1", "g1", ""} {
			_, err := svc.GetArtistsByCountry(ctx, bad, opts, "")
			assert.ErrorIs(t, err, application.ErrInvalidCountry, bad)
		}
	})

	t.Run("unresolved artists validation and errors", func(t *testing.T) {
		want := &db.PaginatedResponse[db.RankedItem[*models.Artist]]{TotalCount: 1}
		repo := &fakeAnalyticsRepository{unresolvedArtists: want}
		svc := newAnalyticsForTest(repo, nil, nil)
		opts := db.GetItemsOpts{Limit: 10, Page: 2}

		got, err := svc.GetUnresolvedArtists(ctx, opts, "alp", " AmbigUous ")
		require.NoError(t, err)
		assert.Same(t, want, got)
		require.NotNil(t, repo.unresolvedArtistsOpts)
		assert.Equal(t, "alp", repo.unresolvedArtistsOpts.Query)
		assert.Equal(t, models.ArtistResolutionReasonAmbiguous, repo.unresolvedArtistsOpts.Reason)
		assert.Equal(t, opts, repo.unresolvedArtistsOpts.GetItemsOpts)

		got, err = svc.GetUnresolvedArtists(ctx, opts, "", "")
		require.NoError(t, err)
		assert.Same(t, want, got)
		assert.Empty(t, repo.unresolvedArtistsOpts.Reason)

		for _, reason := range []string{"not_found", "no_country"} {
			_, err := svc.GetUnresolvedArtists(ctx, opts, "", reason)
			require.NoError(t, err, reason)
			assert.Equal(t, models.ArtistResolutionReason(reason), repo.unresolvedArtistsOpts.Reason)
		}

		for _, bad := range []string{"pending", "resolved", "needs_review", "unknown"} {
			_, err := svc.GetUnresolvedArtists(ctx, opts, "", bad)
			assert.ErrorIs(t, err, application.ErrInvalidResolutionReason, bad)
		}

		wantErr := errors.New("boom")
		_, err = newAnalyticsForTest(&fakeAnalyticsRepository{unresolvedArtistsErr: wantErr}, nil, nil).GetUnresolvedArtists(ctx, opts, "", "")
		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("errors propagate", func(t *testing.T) {
		wantErr := errors.New("boom")
		_, err := newAnalyticsForTest(&fakeAnalyticsRepository{countryErr: wantErr}, nil, nil).GetArtistCountryCounts(ctx, tf)
		assert.ErrorIs(t, err, wantErr)
		_, err = newAnalyticsForTest(&fakeAnalyticsRepository{pendingErr: wantErr}, nil, nil).GetArtistCountryCounts(ctx, tf)
		assert.ErrorIs(t, err, wantErr)
		_, err = newAnalyticsForTest(&fakeAnalyticsRepository{countryArtistsErr: wantErr}, nil, nil).GetArtistsByCountry(ctx, "GB", db.GetItemsOpts{}, "")
		assert.ErrorIs(t, err, wantErr)
	})
}

func TestAnalyticsServiceNowPlaying(t *testing.T) {
	ctx := context.Background()
	track := &models.Track{ID: 42, Title: "Test Track"}

	t.Run("idle", func(t *testing.T) {
		repo := &fakeAnalyticsRepository{trackErr: errors.New("must not be called")}
		cache := newTestCache()
		got, err := newAnalyticsForTest(repo, cache, nil).NowPlaying(ctx)
		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Zero(t, repo.trackID)
	})

	t.Run("nil cache", func(t *testing.T) {
		got, err := newAnalyticsForTest(&fakeAnalyticsRepository{}, nil, nil).NowPlaying(ctx)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("playing", func(t *testing.T) {
		repo := &fakeAnalyticsRepository{track: track}
		cache := newTestCache()
		cache.Set("1", int32(42))
		got, err := newAnalyticsForTest(repo, cache, nil).NowPlaying(ctx)
		require.NoError(t, err)
		assert.Same(t, track, got)
		assert.Equal(t, int32(42), repo.trackID)
	})

	t.Run("invalid cached value", func(t *testing.T) {
		cache := newTestCache()
		cache.Set("1", "bogus")
		_, err := newAnalyticsForTest(&fakeAnalyticsRepository{}, cache, nil).NowPlaying(ctx)
		assert.ErrorIs(t, err, application.ErrInvalidNowPlayingCache)
	})

	t.Run("store error", func(t *testing.T) {
		wantErr := errors.New("db down")
		cache := newTestCache()
		cache.Set("1", int32(42))
		_, err := newAnalyticsForTest(&fakeAnalyticsRepository{trackErr: wantErr}, cache, nil).NowPlaying(ctx)
		require.Error(t, err)
		assert.ErrorIs(t, err, wantErr)
		assert.Contains(t, err.Error(), "failed to fetch currently playing track from database")
	})
}

func TestAnalyticsServiceSearch(t *testing.T) {
	ctx := context.Background()

	t.Run("query", func(t *testing.T) {
		repo := &fakeAnalyticsRepository{
			searchArtists: []*models.Artist{{ID: 1}},
			searchAlbums:  []*models.Album{{ID: 2}},
			searchTracks:  []*models.Track{{ID: 3}},
		}
		got, err := newAnalyticsForTest(repo, nil, nil).Search(ctx, "abc")
		require.NoError(t, err)
		assert.Equal(t, repo.searchArtists, got.Artists)
		assert.Equal(t, repo.searchAlbums, got.Albums)
		assert.Equal(t, repo.searchTracks, got.Tracks)
		assert.Equal(t, "abc", repo.searchQuery)
	})

	t.Run("id mode ignores missing entities", func(t *testing.T) {
		repo := &fakeAnalyticsRepository{
			artist:   &models.Artist{ID: 42},
			albumErr: errors.New("not found"),
			track:    &models.Track{ID: 42},
		}
		got, err := newAnalyticsForTest(repo, nil, nil).Search(ctx, "id:42")
		require.NoError(t, err)
		assert.Equal(t, []*models.Artist{repo.artist}, got.Artists)
		assert.Nil(t, got.Albums)
		assert.Equal(t, []*models.Track{repo.track}, got.Tracks)
		assert.Equal(t, int32(42), repo.artistID)
		assert.Equal(t, int32(42), repo.albumID)
		assert.Equal(t, int32(42), repo.trackID)
	})

	t.Run("errors propagate", func(t *testing.T) {
		wantErr := errors.New("boom")
		for _, repo := range []*fakeAnalyticsRepository{
			{searchArtistsErr: wantErr},
			{searchAlbumsErr: wantErr},
			{searchTracksErr: wantErr},
		} {
			_, err := newAnalyticsForTest(repo, nil, nil).Search(ctx, "q")
			require.Error(t, err)
			assert.ErrorIs(t, err, wantErr)
		}
	})
}

func TestAnalyticsServiceListensAndFirstActivity(t *testing.T) {
	ctx := context.Background()
	opts := db.GetItemsOpts{Limit: 20, Page: 3, Timeframe: db.Timeframe{Period: db.PeriodWeek}}
	repo := &fakeAnalyticsRepository{
		listens:   &db.PaginatedResponse[*models.Listen]{TotalCount: 2},
		firstUnix: 1700000000,
	}
	svc := newAnalyticsForTest(repo, nil, nil)

	listens, err := svc.GetListens(ctx, opts)
	require.NoError(t, err)
	assert.Same(t, repo.listens, listens)
	require.NotNil(t, repo.listensOpts)
	assert.Equal(t, opts, *repo.listensOpts)

	first, err := svc.FirstActivity(ctx)
	require.NoError(t, err)
	assert.Equal(t, time.Unix(1700000000, 0).UTC(), first)
	assert.Equal(t, time.UTC, first.Location())

	wantErr := errors.New("boom")
	repo.listensErr = wantErr
	repo.firstErr = wantErr
	_, err = svc.GetListens(ctx, opts)
	assert.ErrorIs(t, err, wantErr)
	_, err = svc.FirstActivity(ctx)
	assert.ErrorIs(t, err, wantErr)
}
