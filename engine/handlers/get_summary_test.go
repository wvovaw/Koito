package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

type summaryErrorTestRepo struct {
	ports.StatsRepository
	failAt         string
	err            error
	ctxSeen        context.Context
	topArtistsOpts *db.GetItemsOpts
}

func (r *summaryErrorTestRepo) failure(method string) error {
	if r.failAt == method {
		return r.err
	}
	return nil
}

func (r *summaryErrorTestRepo) GetTopArtistsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	r.ctxSeen = ctx
	r.topArtistsOpts = &opts
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.failure("GetTopArtistsPaginated"); err != nil {
		return nil, err
	}
	return &db.PaginatedResponse[db.RankedItem[*models.Artist]]{}, nil
}

func (r *summaryErrorTestRepo) GetArtistStats(context.Context, db.Timeframe, []int32) (map[int32]db.ItemStats, error) {
	if err := r.failure("GetArtistStats"); err != nil {
		return nil, err
	}
	return map[int32]db.ItemStats{}, nil
}

func (r *summaryErrorTestRepo) GetTopAlbumsPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error) {
	if err := r.failure("GetTopAlbumsPaginated"); err != nil {
		return nil, err
	}
	return &db.PaginatedResponse[db.RankedItem[*models.Album]]{}, nil
}

func (r *summaryErrorTestRepo) GetAlbumStats(context.Context, db.Timeframe, []int32) (map[int32]db.ItemStats, error) {
	if err := r.failure("GetAlbumStats"); err != nil {
		return nil, err
	}
	return map[int32]db.ItemStats{}, nil
}

func (r *summaryErrorTestRepo) GetTopTracksPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error) {
	if err := r.failure("GetTopTracksPaginated"); err != nil {
		return nil, err
	}
	return &db.PaginatedResponse[db.RankedItem[*models.Track]]{}, nil
}

func (r *summaryErrorTestRepo) GetTrackStats(context.Context, db.Timeframe, []int32) (map[int32]db.ItemStats, error) {
	if err := r.failure("GetTrackStats"); err != nil {
		return nil, err
	}
	return map[int32]db.ItemStats{}, nil
}

func (r *summaryErrorTestRepo) CountTimeListened(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountTimeListened"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountListens(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountListens"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountTracks(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountTracks"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountAlbums(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountAlbums"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountArtists(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountArtists"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountNewTracks(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountNewTracks"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountNewAlbums(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountNewAlbums"); err != nil {
		return 0, err
	}
	return 0, nil
}

func (r *summaryErrorTestRepo) CountNewArtists(context.Context, db.Timeframe) (int64, error) {
	if err := r.failure("CountNewArtists"); err != nil {
		return 0, err
	}
	return 0, nil
}

func TestSummaryHandlerStoreErrors(t *testing.T) {
	methods := []string{
		"GetTopArtistsPaginated",
		"GetArtistStats",
		"GetTopAlbumsPaginated",
		"GetAlbumStats",
		"GetTopTracksPaginated",
		"GetTrackStats",
		"CountTimeListened",
		"CountListens",
		"CountTracks",
		"CountAlbums",
		"CountArtists",
		"CountNewTracks",
		"CountNewAlbums",
		"CountNewArtists",
	}
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			repo := &summaryErrorTestRepo{failAt: method, err: errors.New("secret store detail")}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/summary?tz=UTC", nil)

			handlers.SummaryHandler(newTestAnalyticsService(repo, nil, nil)).ServeHTTP(rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.True(t, json.Valid(rec.Body.Bytes()))
			assert.Equal(t, "failed to generate summary", responseError(t, rec))
			assert.NotContains(t, rec.Body.String(), "secret store detail")
			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Len(t, body, 1)
		})
	}
}

type summaryCustomError struct {
	detail string
}

func (e summaryCustomError) Error() string {
	return e.detail
}

func TestSummaryHandlerErrorTypes(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		hidden string
	}{
		{name: "plain error", err: errors.New("secret plain detail"), hidden: "secret plain detail"},
		{name: "wrapped error", err: fmt.Errorf("outer: %w", errors.New("secret wrapped detail")), hidden: "secret wrapped detail"},
		{name: "wrapped not found", err: fmt.Errorf("store: %w", db.ErrNotFound), hidden: "not found"},
		{name: "wrapped conflict", err: fmt.Errorf("store: %w", db.ErrConflict), hidden: "conflict"},
		{name: "custom error type", err: summaryCustomError{detail: "custom secret detail"}, hidden: "custom secret detail"},
		{name: "context canceled error", err: context.Canceled, hidden: "context canceled"},
		{name: "context deadline error", err: context.DeadlineExceeded, hidden: "deadline exceeded"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &summaryErrorTestRepo{failAt: "GetTopArtistsPaginated", err: tc.err}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/summary", nil)

			handlers.SummaryHandler(newTestAnalyticsService(repo, nil, nil)).ServeHTTP(rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, "failed to generate summary", responseError(t, rec))
			assert.NotContains(t, rec.Body.String(), tc.hidden)
		})
	}

	t.Run("canceled request context", func(t *testing.T) {
		repo := &summaryErrorTestRepo{}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequest(http.MethodGet, "/summary", nil).WithContext(ctx)
		rec := httptest.NewRecorder()

		handlers.SummaryHandler(newTestAnalyticsService(repo, nil, nil)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "failed to generate summary", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "context canceled")
	})
}

type summaryRequestCtxKey struct{}

func TestSummaryHandlerContextAndTimeframe(t *testing.T) {
	repo := &summaryErrorTestRepo{}
	ctx := context.WithValue(context.Background(), summaryRequestCtxKey{}, "request-value")
	req := httptest.NewRequest(http.MethodGet, "/summary?period=week&tz=UTC", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	handlers.SummaryHandler(newTestAnalyticsService(repo, nil, nil)).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "request-value", repo.ctxSeen.Value(summaryRequestCtxKey{}))
	require.NotNil(t, repo.topArtistsOpts)
	assert.Equal(t, 1, repo.topArtistsOpts.Page)
	assert.Equal(t, 5, repo.topArtistsOpts.Limit)
	assert.Equal(t, db.PeriodWeek, repo.topArtistsOpts.Timeframe.Period)
	require.NotNil(t, repo.topArtistsOpts.Timeframe.Timezone)
	assert.Equal(t, "UTC", repo.topArtistsOpts.Timeframe.Timezone.String())
}

func TestSummaryHandlerInvalidQuery(t *testing.T) {
	cases := []struct {
		name   string
		target string
		msg    string
	}{
		{name: "invalid period", target: "/summary?period=hour", msg: "invalid period parameter"},
		{name: "invalid year", target: "/summary?year=abc", msg: "invalid year parameter"},
		{name: "invalid month", target: "/summary?month=13", msg: "invalid month parameter"},
		{name: "invalid week", target: "/summary?week=54", msg: "invalid week parameter"},
		{name: "invalid from", target: "/summary?from=abc", msg: "invalid from parameter"},
		{name: "invalid to", target: "/summary?to=abc", msg: "invalid to parameter"},
		{name: "invalid tz", target: "/summary?tz=Not/A_Zone", msg: "invalid tz parameter"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &summaryErrorTestRepo{failAt: "GetTopArtistsPaginated", err: errors.New("must not be called")}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)

			handlers.SummaryHandler(newTestAnalyticsService(repo, nil, nil)).ServeHTTP(rec, req)

			require.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tc.msg, responseError(t, rec))
			assert.Nil(t, repo.ctxSeen)
		})
	}
}

func TestSummaryHandlerWithStoreData(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(ctx) })

	user, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "listener", Password: "password123"})
	require.NoError(t, err)

	const (
		from = int64(1704067200) // 2024-01-01T00:00:00Z
		to   = int64(1704153600) // 2024-01-02T00:00:00Z
	)
	for i := 1; i <= 6; i++ {
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: fmt.Sprintf("Artist %d", i)})
		require.NoError(t, err)
		album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     fmt.Sprintf("Album %d", i),
			ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     fmt.Sprintf("Track %d", i),
			AlbumID:   album.ID,
			ArtistIDs: []int32{artist.ID},
			Duration:  60,
		})
		require.NoError(t, err)
		for j := range 7 - i {
			require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
				TrackID: track.ID,
				Time:    time.Unix(from+int64(j*60+i), 0).UTC(),
				UserID:  user.ID,
			}))
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/summary?from=%d&to=%d&tz=UTC", from, to), nil)
	handlers.SummaryHandler(newTestAnalyticsService(store, nil, nil)).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.True(t, json.Valid(rec.Body.Bytes()))

	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	assert.NotContains(t, raw, "title")
	for _, key := range []string{"top_artists", "top_albums", "top_tracks"} {
		items, ok := raw[key].([]any)
		require.True(t, ok, "%s must be a JSON array", key)
		assert.Len(t, items, 5, key)
	}

	var resp dto.Summary
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 21, resp.Plays)
	assert.Equal(t, 21, resp.MinutesListened)
	assert.Equal(t, 21, resp.AvgMinutesPerDay)
	assert.Equal(t, float32(21), resp.AvgPlaysPerDay)
	assert.Equal(t, 6, resp.UniqueTracks)
	assert.Equal(t, 6, resp.UniqueAlbums)
	assert.Equal(t, 6, resp.UniqueArtists)
	assert.Equal(t, 6, resp.NewTracks)
	assert.Equal(t, 6, resp.NewAlbums)
	assert.Equal(t, 6, resp.NewArtists)

	require.Len(t, resp.TopArtists, 5)
	for i, ranked := range resp.TopArtists {
		wantCount := int64(6 - i)
		assert.Equal(t, wantCount, ranked.Item.ListenCount)
		assert.Equal(t, wantCount*60, ranked.Item.TimeListened)
		assert.Equal(t, fmt.Sprintf("Artist %d", i+1), ranked.Item.Name)
	}
	require.Len(t, resp.TopAlbums, 5)
	for i, ranked := range resp.TopAlbums {
		wantCount := int64(6 - i)
		assert.Equal(t, wantCount, ranked.Item.ListenCount)
		assert.Equal(t, wantCount*60, ranked.Item.TimeListened)
		assert.Equal(t, fmt.Sprintf("Album %d", i+1), ranked.Item.Title)
	}
	require.Len(t, resp.TopTracks, 5)
	for i, ranked := range resp.TopTracks {
		wantCount := int64(6 - i)
		assert.Equal(t, wantCount, ranked.Item.ListenCount)
		assert.Equal(t, wantCount*60, ranked.Item.TimeListened)
		assert.Equal(t, fmt.Sprintf("Track %d", i+1), ranked.Item.Title)
	}
}
