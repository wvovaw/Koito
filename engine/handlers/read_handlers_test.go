package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

type readHandlersTestRepo struct {
	ports.StatsRepository

	artist           *models.Artist
	artistErr        error
	album            *models.Album
	albumErr         error
	track            *models.Track
	trackErr         error
	artistAliases    []models.Alias
	artistAliasesErr error
	albumAliases     []models.Alias
	albumAliasesErr  error
	trackAliases     []models.Alias
	trackAliasesErr  error
	albumArtists     []*models.Artist
	albumArtistsErr  error
	trackArtists     []*models.Artist
	trackArtistsErr  error
	interest         []db.InterestBucket
	interestErr      error
	interestOpts     []db.GetInterestOpts
	activityErr      error
	streakErr        error
	activity         []db.ListenActivityItem
	streak           int
	lastActivityOpts *db.ListenActivityOpts
	lastStreakOpts   *db.ListenActivityOpts
	topArtists       *db.PaginatedResponse[db.RankedItem[*models.Artist]]
	topArtistsErr    error
	topAlbums        *db.PaginatedResponse[db.RankedItem[*models.Album]]
	topAlbumsErr     error
	topTracks        *db.PaginatedResponse[db.RankedItem[*models.Track]]
	topTracksErr     error
	searchArtists    []*models.Artist
	searchAlbums     []*models.Album
	searchTracks     []*models.Track
	searchErr        error
	searchAlbumsErr  error
	searchTracksErr  error
	listens          *db.PaginatedResponse[*models.Listen]
	listensErr       error
}

func (r *readHandlersTestRepo) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return r.artist, r.artistErr
}

func (r *readHandlersTestRepo) GetAlbum(context.Context, db.GetAlbumOpts) (*models.Album, error) {
	return r.album, r.albumErr
}

func (r *readHandlersTestRepo) GetTrack(context.Context, db.GetTrackOpts) (*models.Track, error) {
	return r.track, r.trackErr
}

func (r *readHandlersTestRepo) GetAllArtistAliases(context.Context, int32) ([]models.Alias, error) {
	return r.artistAliases, r.artistAliasesErr
}

func (r *readHandlersTestRepo) GetAllAlbumAliases(context.Context, int32) ([]models.Alias, error) {
	return r.albumAliases, r.albumAliasesErr
}

func (r *readHandlersTestRepo) GetAllTrackAliases(context.Context, int32) ([]models.Alias, error) {
	return r.trackAliases, r.trackAliasesErr
}

func (r *readHandlersTestRepo) GetArtistsForAlbum(context.Context, int32) ([]*models.Artist, error) {
	return r.albumArtists, r.albumArtistsErr
}

func (r *readHandlersTestRepo) GetArtistsForTrack(context.Context, int32) ([]*models.Artist, error) {
	return r.trackArtists, r.trackArtistsErr
}

func (r *readHandlersTestRepo) GetInterest(_ context.Context, opts db.GetInterestOpts) ([]db.InterestBucket, error) {
	r.interestOpts = append(r.interestOpts, opts)
	return r.interest, r.interestErr
}

func (r *readHandlersTestRepo) GetListenActivity(_ context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error) {
	r.lastActivityOpts = &opts
	return r.activity, r.activityErr
}

func (r *readHandlersTestRepo) GetListenStreak(_ context.Context, opts db.ListenActivityOpts) (int, error) {
	r.lastStreakOpts = &opts
	return r.streak, r.streakErr
}

func (r *readHandlersTestRepo) GetTopArtistsPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	return r.topArtists, r.topArtistsErr
}

func (r *readHandlersTestRepo) GetTopAlbumsPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error) {
	return r.topAlbums, r.topAlbumsErr
}

func (r *readHandlersTestRepo) GetTopTracksPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error) {
	return r.topTracks, r.topTracksErr
}

func (r *readHandlersTestRepo) SearchArtists(context.Context, string) ([]*models.Artist, error) {
	return r.searchArtists, r.searchErr
}

func (r *readHandlersTestRepo) SearchAlbums(context.Context, string) ([]*models.Album, error) {
	return r.searchAlbums, r.searchAlbumsErr
}

func (r *readHandlersTestRepo) SearchTracks(context.Context, string) ([]*models.Track, error) {
	return r.searchTracks, r.searchTracksErr
}

func (r *readHandlersTestRepo) GetListensPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	return r.listens, r.listensErr
}

func TestGetListenActivityHandler(t *testing.T) {
	t.Run("invalid range returns 400", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?range=abc", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil))(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		var resp struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Equal(t, "invalid range parameter", resp.Error)
	})

	t.Run("success returns activity and streak", func(t *testing.T) {
		repo := &readHandlersTestRepo{
			activity: []db.ListenActivityItem{
				{Start: time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC), Listens: 2},
			},
			streak: 5,
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?year=2024&month=1&step=day&tz=UTC", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(repo, nil, nil))(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var resp handlers.ListenActivityResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Activity, 31)
		require.Equal(t, int64(2), resp.Activity[0].Listens)
		require.Equal(t, 5, resp.Streak)
	})

	t.Run("store errors return 500", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?tz=UTC", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(&readHandlersTestRepo{activityErr: errors.New("db down")}, nil, nil))(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/listen-activity?tz=UTC", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(&readHandlersTestRepo{streakErr: errors.New("db down")}, nil, nil))(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		var resp struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Equal(t, "failed to retrieve listen streak", resp.Error)
	})

	t.Run("invalid numeric parameters return 400", func(t *testing.T) {
		tests := []struct {
			name string
			url  string
			msg  string
		}{
			{name: "range", url: "/listen-activity?range=x", msg: "invalid range parameter"},
			{name: "month", url: "/listen-activity?month=x", msg: "invalid month parameter"},
			{name: "year", url: "/listen-activity?year=x", msg: "invalid year parameter"},
			{name: "artist", url: "/listen-activity?artist_id=x", msg: "invalid artist ID parameter"},
			{name: "album", url: "/listen-activity?album_id=x", msg: "invalid album ID parameter"},
			{name: "track", url: "/listen-activity?track_id=x", msg: "invalid track ID parameter"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, tc.url, nil)
				handlers.GetListenActivityHandler(newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil))(rec, req)
				require.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Equal(t, tc.msg, responseError(t, rec))
			})
		}
	})

	t.Run("invalid ranged and semantic parameters return 400", func(t *testing.T) {
		tests := []struct {
			name string
			url  string
			msg  string
		}{
			{name: "range zero", url: "/listen-activity?range=0", msg: "invalid range parameter"},
			{name: "range negative", url: "/listen-activity?range=-1", msg: "invalid range parameter"},
			{name: "month zero", url: "/listen-activity?month=0", msg: "invalid month parameter"},
			{name: "month out of range", url: "/listen-activity?month=13", msg: "invalid month parameter"},
			{name: "year zero", url: "/listen-activity?year=0", msg: "invalid year parameter"},
			{name: "artist id zero", url: "/listen-activity?artist_id=0", msg: "invalid artist ID parameter"},
			{name: "album id negative", url: "/listen-activity?album_id=-1", msg: "invalid album ID parameter"},
			{name: "track id non numeric", url: "/listen-activity?track_id=x", msg: "invalid track ID parameter"},
			{name: "month requires year", url: "/listen-activity?month=3", msg: "month parameter requires year parameter"},
			{name: "unknown step", url: "/listen-activity?step=bogus", msg: "invalid step parameter"},
			{name: "invalid tz", url: "/listen-activity?tz=Not/A_Zone", msg: "invalid tz parameter"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, tc.url, nil)
				handlers.GetListenActivityHandler(newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil))(rec, req)
				require.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.Equal(t, tc.msg, responseError(t, rec))
			})
		}
	})

	t.Run("range defaults to twelve", func(t *testing.T) {
		repo := &readHandlersTestRepo{}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?year=2024&month=1&tz=UTC", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(repo, nil, nil))(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, repo.lastActivityOpts)
		assert.Equal(t, db.DefaultRange, repo.lastActivityOpts.Range)
	})

	t.Run("step and ids are passed to the service", func(t *testing.T) {
		steps := []struct {
			query string
			want  db.StepInterval
		}{
			{query: "", want: db.StepDay},
			{query: "&step=WEEK", want: db.StepWeek},
			{query: "&step=month", want: db.StepMonth},
			{query: "&step=year", want: db.StepYear},
		}
		for _, tc := range steps {
			repo := &readHandlersTestRepo{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/listen-activity?year=2024&month=1"+tc.query, nil)
			handlers.GetListenActivityHandler(newTestAnalyticsService(repo, nil, nil))(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			require.NotNil(t, repo.lastActivityOpts)
			assert.Equal(t, tc.want, repo.lastActivityOpts.Step)
			require.NotNil(t, repo.lastStreakOpts)
			assert.Equal(t, tc.want, repo.lastStreakOpts.Step)
		}

		repo := &readHandlersTestRepo{}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?range=6&year=2024&month=2&artist_id=1&album_id=2&track_id=3&tz=America/New_York", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(repo, nil, nil))(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, repo.lastActivityOpts)
		opts := *repo.lastActivityOpts
		assert.Equal(t, 6, opts.Range)
		assert.Equal(t, 2024, opts.Year)
		assert.Equal(t, 2, opts.Month)
		assert.Equal(t, int32(1), opts.ArtistID)
		assert.Equal(t, int32(2), opts.AlbumID)
		assert.Equal(t, int32(3), opts.TrackID)
		require.NotNil(t, opts.Timezone)
		assert.Equal(t, "America/New_York", opts.Timezone.String())
	})

	t.Run("local timezone falls back to UTC", func(t *testing.T) {
		repo := &readHandlersTestRepo{}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listen-activity?year=2024&month=1&tz=Local", nil)
		handlers.GetListenActivityHandler(newTestAnalyticsService(repo, nil, nil))(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, repo.lastActivityOpts)
		require.NotNil(t, repo.lastActivityOpts.Timezone)
		wantTZ := time.Now().Location().String()
		if strings.EqualFold(wantTZ, "local") {
			wantTZ = "UTC"
		}
		assert.Equal(t, wantTZ, repo.lastActivityOpts.Timezone.String())
	})
}

func TestReadHandlersSuccess(t *testing.T) {
	repo := &readHandlersTestRepo{
		artist:        &models.Artist{ID: 1, Name: "Artist"},
		album:         &models.Album{ID: 2, Title: "Album"},
		track:         &models.Track{ID: 3, Title: "Track"},
		artistAliases: []models.Alias{{Alias: "Artist Alias"}},
		albumAliases:  []models.Alias{{Alias: "Album Alias"}},
		trackAliases:  []models.Alias{{Alias: "Track Alias"}},
		albumArtists:  []*models.Artist{{ID: 1, Name: "Artist"}},
		trackArtists:  []*models.Artist{{ID: 1, Name: "Artist"}},
		interest:      []db.InterestBucket{{ListenCount: 2}},
		topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
			Items:      []db.RankedItem[*models.Artist]{{Rank: 1, Item: &models.Artist{ID: 1, Name: "Artist"}}},
			TotalCount: 1,
		},
		topAlbums: &db.PaginatedResponse[db.RankedItem[*models.Album]]{
			Items:      []db.RankedItem[*models.Album]{{Rank: 1, Item: &models.Album{ID: 2, Title: "Album"}}},
			TotalCount: 1,
		},
		topTracks: &db.PaginatedResponse[db.RankedItem[*models.Track]]{
			Items:      []db.RankedItem[*models.Track]{{Rank: 1, Item: &models.Track{ID: 3, Title: "Track"}}},
			TotalCount: 1,
		},
		searchArtists: []*models.Artist{{ID: 1, Name: "Artist"}},
		searchAlbums:  []*models.Album{{ID: 2, Title: "Album"}},
		searchTracks:  []*models.Track{{ID: 3, Title: "Track"}},
		listens: &db.PaginatedResponse[*models.Listen]{
			Items:      []*models.Listen{{ID: 1}},
			TotalCount: 1,
		},
	}
	svc := newTestAnalyticsService(repo, nil, nil)
	r := chi.NewRouter()
	r.Get("/artist/{id}", handlers.GetArtistHandler(svc))
	r.Get("/artist/{id}/aliases", handlers.GetArtistAliasesHandler(svc))
	r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(svc))
	r.Get("/album/{id}", handlers.GetAlbumHandler(svc))
	r.Get("/album/{id}/artists", handlers.GetArtistsForAlbumHandler(svc))
	r.Get("/album/{id}/aliases", handlers.GetAlbumAliasesHandler(svc))
	r.Get("/album/{id}/interest", handlers.GetAlbumInterestHandler(svc))
	r.Get("/track/{id}", handlers.GetTrackHandler(svc))
	r.Get("/track/{id}/artists", handlers.GetArtistsForTrackHandler(svc))
	r.Get("/track/{id}/aliases", handlers.GetTrackAliasesHandler(svc))
	r.Get("/track/{id}/interest", handlers.GetTrackInterestHandler(svc))
	r.Get("/top/artists", handlers.GetTopArtistsHandler(svc))
	r.Get("/top/albums", handlers.GetTopAlbumsHandler(svc))
	r.Get("/top/tracks", handlers.GetTopTracksHandler(svc))
	r.Get("/listens", handlers.GetListensHandler(svc))
	r.Get("/search", handlers.SearchHandler(svc))
	r.Get("/search-id", handlers.SearchHandler(svc))

	gets := []struct {
		name   string
		target string
		check  func(*testing.T, []byte)
	}{
		{name: "artist", target: "/artist/1", check: func(t *testing.T, b []byte) {
			var v models.Artist
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int32(1), v.ID)
		}},
		{name: "artist aliases", target: "/artist/1/aliases", check: func(t *testing.T, b []byte) {
			var v []models.Alias
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "artist interest", target: "/artist/1/interest?buckets=4", check: func(t *testing.T, b []byte) {
			var v []db.InterestBucket
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "album", target: "/album/1", check: func(t *testing.T, b []byte) {
			var v models.Album
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int32(2), v.ID)
		}},
		{name: "album artists", target: "/album/1/artists", check: func(t *testing.T, b []byte) {
			var v []*models.Artist
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "album aliases", target: "/album/1/aliases", check: func(t *testing.T, b []byte) {
			var v []models.Alias
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "album interest", target: "/album/1/interest?buckets=4", check: func(t *testing.T, b []byte) {
			var v []db.InterestBucket
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "track", target: "/track/1", check: func(t *testing.T, b []byte) {
			var v models.Track
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int32(3), v.ID)
		}},
		{name: "track artists", target: "/track/1/artists", check: func(t *testing.T, b []byte) {
			var v []*models.Artist
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "track aliases", target: "/track/1/aliases", check: func(t *testing.T, b []byte) {
			var v []models.Alias
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "track interest", target: "/track/1/interest?buckets=4", check: func(t *testing.T, b []byte) {
			var v []db.InterestBucket
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v, 1)
		}},
		{name: "top artists", target: "/top/artists", check: func(t *testing.T, b []byte) {
			var v db.PaginatedResponse[db.RankedItem[*models.Artist]]
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int64(1), v.TotalCount)
		}},
		{name: "top albums", target: "/top/albums", check: func(t *testing.T, b []byte) {
			var v db.PaginatedResponse[db.RankedItem[*models.Album]]
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int64(1), v.TotalCount)
		}},
		{name: "top tracks", target: "/top/tracks", check: func(t *testing.T, b []byte) {
			var v db.PaginatedResponse[db.RankedItem[*models.Track]]
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int64(1), v.TotalCount)
		}},
		{name: "listens", target: "/listens", check: func(t *testing.T, b []byte) {
			var v db.PaginatedResponse[*models.Listen]
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Equal(t, int64(1), v.TotalCount)
		}},
		{name: "search", target: "/search?q=abc", check: func(t *testing.T, b []byte) {
			var v handlers.SearchResults
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v.Artists, 1)
			assert.Len(t, v.Albums, 1)
			assert.Len(t, v.Tracks, 1)
		}},
		{name: "search by id", target: "/search-id?q=id:42", check: func(t *testing.T, b []byte) {
			var v handlers.SearchResults
			require.NoError(t, json.Unmarshal(b, &v))
			assert.Len(t, v.Artists, 1)
			assert.Len(t, v.Albums, 1)
			assert.Len(t, v.Tracks, 1)
		}},
	}

	for _, tc := range gets {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.True(t, json.Valid(rec.Body.Bytes()))
			tc.check(t, rec.Body.Bytes())
		})
	}

	require.Len(t, repo.interestOpts, 3)
	assert.Equal(t, []db.GetInterestOpts{
		{ArtistID: 1, Buckets: 4},
		{AlbumID: 1, Buckets: 4},
		{TrackID: 1, Buckets: 4},
	}, repo.interestOpts)
}

func TestReadHandlersInvalidIDsAndStoreErrors(t *testing.T) {
	svc := newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil)
	r := chi.NewRouter()
	r.Get("/artist/{id}", handlers.GetArtistHandler(svc))
	r.Get("/artist/{id}/aliases", handlers.GetArtistAliasesHandler(svc))
	r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(svc))
	r.Get("/album/{id}", handlers.GetAlbumHandler(svc))
	r.Get("/album/{id}/artists", handlers.GetArtistsForAlbumHandler(svc))
	r.Get("/album/{id}/aliases", handlers.GetAlbumAliasesHandler(svc))
	r.Get("/album/{id}/interest", handlers.GetAlbumInterestHandler(svc))
	r.Get("/track/{id}", handlers.GetTrackHandler(svc))
	r.Get("/track/{id}/artists", handlers.GetArtistsForTrackHandler(svc))
	r.Get("/track/{id}/aliases", handlers.GetTrackAliasesHandler(svc))
	r.Get("/track/{id}/interest", handlers.GetTrackInterestHandler(svc))

	for _, prefix := range []string{"artist", "album", "track"} {
		for _, suffix := range []string{"", "/aliases", "/artists", "/interest"} {
			if prefix == "artist" && suffix == "/artists" {
				continue
			}
			target := "/" + prefix + "/abc" + suffix
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
			require.Equal(t, http.StatusBadRequest, rec.Code, target)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, responseError(t, rec), target)
		}

		bucketTests := []struct {
			name   string
			target string
			msg    string
		}{
			{name: "missing", target: "/" + prefix + "/1/interest", msg: "parameter 'buckets' must be an integer"},
			{name: "non numeric", target: "/" + prefix + "/1/interest?buckets=x", msg: "parameter 'buckets' must be an integer"},
			{name: "zero", target: "/" + prefix + "/1/interest?buckets=0", msg: "parameter 'buckets' must be at least 1"},
			{name: "negative", target: "/" + prefix + "/1/interest?buckets=-2", msg: "parameter 'buckets' must be at least 1"},
		}
		for _, bt := range bucketTests {
			t.Run(prefix+"/"+bt.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bt.target, nil))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.Equal(t, bt.msg, responseError(t, rec))
			})
		}
	}

	boom := errors.New("store down")
	errorRepos := []struct {
		name   string
		target string
		repo   *readHandlersTestRepo
		status int
		msg    string
	}{
		{name: "artist aliases error", target: "/artist/1/aliases", repo: &readHandlersTestRepo{artistAliasesErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve aliases"},
		{name: "album aliases error", target: "/album/1/aliases", repo: &readHandlersTestRepo{albumAliasesErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve aliases"},
		{name: "track aliases error", target: "/track/1/aliases", repo: &readHandlersTestRepo{trackAliasesErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve aliases"},
		{name: "album artists error", target: "/album/1/artists", repo: &readHandlersTestRepo{albumArtistsErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve artists"},
		{name: "track artists error", target: "/track/1/artists", repo: &readHandlersTestRepo{trackArtistsErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve artists"},
		{name: "artist interest error", target: "/artist/1/interest?buckets=4", repo: &readHandlersTestRepo{interestErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve interest"},
		{name: "album interest error", target: "/album/1/interest?buckets=4", repo: &readHandlersTestRepo{interestErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve interest"},
		{name: "track interest error", target: "/track/1/interest?buckets=4", repo: &readHandlersTestRepo{interestErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve interest"},
		{name: "album not found", target: "/album/1", repo: &readHandlersTestRepo{albumErr: db.ErrNotFound}, status: http.StatusNotFound, msg: "album with specified id could not be found"},
		{name: "track not found", target: "/track/1", repo: &readHandlersTestRepo{trackErr: db.ErrNotFound}, status: http.StatusNotFound, msg: "track with specified id could not be found"},
		{name: "album store error", target: "/album/1", repo: &readHandlersTestRepo{albumErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve album"},
		{name: "track store error", target: "/track/1", repo: &readHandlersTestRepo{trackErr: boom}, status: http.StatusInternalServerError, msg: "failed to retrieve track"},
		{name: "top albums error", target: "/top/albums", repo: &readHandlersTestRepo{topAlbumsErr: boom}, status: http.StatusInternalServerError, msg: "failed to get albums"},
		{name: "top tracks error", target: "/top/tracks", repo: &readHandlersTestRepo{topTracksErr: boom}, status: http.StatusInternalServerError, msg: "failed to get tracks"},
		{name: "search albums error", target: "/search?q=x", repo: &readHandlersTestRepo{searchAlbumsErr: boom}, status: http.StatusInternalServerError, msg: "failed to search in database"},
		{name: "search tracks error", target: "/search?q=x", repo: &readHandlersTestRepo{searchTracksErr: boom}, status: http.StatusInternalServerError, msg: "failed to search in database"},
	}
	for _, tc := range errorRepos {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			svc := newTestAnalyticsService(tc.repo, nil, nil)
			r.Get("/artist/{id}", handlers.GetArtistHandler(svc))
			r.Get("/artist/{id}/aliases", handlers.GetArtistAliasesHandler(svc))
			r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(svc))
			r.Get("/album/{id}", handlers.GetAlbumHandler(svc))
			r.Get("/album/{id}/artists", handlers.GetArtistsForAlbumHandler(svc))
			r.Get("/album/{id}/aliases", handlers.GetAlbumAliasesHandler(svc))
			r.Get("/album/{id}/interest", handlers.GetAlbumInterestHandler(svc))
			r.Get("/track/{id}", handlers.GetTrackHandler(svc))
			r.Get("/track/{id}/artists", handlers.GetArtistsForTrackHandler(svc))
			r.Get("/track/{id}/aliases", handlers.GetTrackAliasesHandler(svc))
			r.Get("/track/{id}/interest", handlers.GetTrackInterestHandler(svc))
			r.Get("/top/albums", handlers.GetTopAlbumsHandler(svc))
			r.Get("/top/tracks", handlers.GetTopTracksHandler(svc))
			r.Get("/search", handlers.SearchHandler(svc))

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			require.Equal(t, tc.status, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Contains(t, responseError(t, rec), tc.msg)
		})
	}
}

type failingStatsRepo struct {
	ports.StatsRepository
	err error
}

func (r failingStatsRepo) CountListens(context.Context, db.Timeframe) (int64, error) {
	return 0, r.err
}

func TestStatsHandlerStoreError(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stats?period=all_time&tz=UTC", nil)
	handlers.StatsHandler(newTestStatsService(failingStatsRepo{err: errors.New("store down")}, nil))(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "failed to get statistics", responseError(t, rec))
	assert.NotContains(t, rec.Body.String(), "store down")
}

func TestSummaryHandlerSuccessEmptyDB(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/summary?from=1704067200&to=1704153600&tz=UTC", nil)
	handlers.SummaryHandler(newTestAnalyticsService(store, nil, nil)).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var resp struct {
		Plays           int `json:"plays"`
		MinutesListened int `json:"minutes_listened"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Zero(t, resp.Plays)
	assert.Zero(t, resp.MinutesListened)
}

func TestReadHandlersInvalidQueryParams(t *testing.T) {
	svc := newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil)
	statsSvc := newTestStatsService(failingStatsRepo{err: errors.New("unused")}, nil)
	r := chi.NewRouter()
	r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(svc))
	r.Get("/album/{id}/interest", handlers.GetAlbumInterestHandler(svc))
	r.Get("/track/{id}/interest", handlers.GetTrackInterestHandler(svc))
	r.Get("/top/artists", handlers.GetTopArtistsHandler(svc))
	r.Get("/top/albums", handlers.GetTopAlbumsHandler(svc))
	r.Get("/top/tracks", handlers.GetTopTracksHandler(svc))
	r.Get("/artist-countries", handlers.GetArtistCountryCountsHandler(svc))
	r.Get("/artist-countries/{country}/artists", handlers.GetArtistsByCountryHandler(svc))
	r.Get("/listens", handlers.GetListensHandler(svc))
	r.Get("/listen-activity", handlers.GetListenActivityHandler(svc))
	r.Get("/stats", handlers.StatsHandler(statsSvc))
	r.Get("/summary", handlers.SummaryHandler(svc))

	tests := []struct {
		name   string
		target string
		msg    string
	}{
		{name: "top artists limit", target: "/top/artists?limit=0", msg: "invalid limit parameter"},
		{name: "top albums page", target: "/top/albums?page=abc", msg: "invalid page parameter"},
		{name: "top tracks period", target: "/top/tracks?period=hour", msg: "invalid period parameter"},
		{name: "listens tz", target: "/listens?tz=Not/A_Zone", msg: "invalid tz parameter"},
		{name: "listens ids", target: "/listens?track_id=0", msg: "invalid track ID parameter"},
		{name: "stats month", target: "/stats?month=13", msg: "invalid month parameter"},
		{name: "summary year", target: "/summary?year=abc", msg: "invalid year parameter"},
		{name: "artist countries period", target: "/artist-countries?period=bogus", msg: "invalid period parameter"},
		{name: "artists by country limit", target: "/artist-countries/US/artists?limit=501", msg: "invalid limit parameter"},
		{name: "artist interest buckets", target: "/artist/1/interest?buckets=0", msg: "parameter 'buckets' must be at least 1"},
		{name: "album interest buckets", target: "/album/1/interest?buckets=-1", msg: "parameter 'buckets' must be at least 1"},
		{name: "track interest buckets", target: "/track/1/interest?buckets=x", msg: "parameter 'buckets' must be an integer"},
		{name: "listen activity step", target: "/listen-activity?step=bogus", msg: "invalid step parameter"},
		{name: "listen activity month without year", target: "/listen-activity?month=1", msg: "month parameter requires year parameter"},
		{name: "listen activity range", target: "/listen-activity?range=0", msg: "invalid range parameter"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			require.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tc.msg, responseError(t, rec))
		})
	}
}

func TestMigratedReadHandlerErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("summary", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/summary", nil)
		handlers.SummaryHandler(newTestAnalyticsService(&readHandlersTestRepo{topArtistsErr: boom}, nil, nil)).ServeHTTP(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("top artists", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/top/artists", nil)
		handlers.GetTopArtistsHandler(newTestAnalyticsService(&readHandlersTestRepo{topArtistsErr: boom}, nil, nil))(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("search", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/search?q=x", nil)
		handlers.SearchHandler(newTestAnalyticsService(&readHandlersTestRepo{searchErr: boom}, nil, nil)).ServeHTTP(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("listens", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/listens", nil)
		handlers.GetListensHandler(newTestAnalyticsService(&readHandlersTestRepo{listensErr: boom}, nil, nil))(rec, req)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to get listens", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "boom")
	})

	t.Run("artist and interest", func(t *testing.T) {
		svc := newTestAnalyticsService(&readHandlersTestRepo{artistErr: boom, interestErr: boom}, nil, nil)
		r := chi.NewRouter()
		r.Get("/artist/{id}", handlers.GetArtistHandler(svc))
		r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(svc))

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/abc", nil))
		require.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1", nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1/interest?buckets=x", nil))
		require.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1/interest?buckets=5", nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to retrieve interest", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "boom")
	})

	t.Run("not found", func(t *testing.T) {
		svc := newTestAnalyticsService(&readHandlersTestRepo{artistErr: db.ErrNotFound}, nil, nil)
		r := chi.NewRouter()
		r.Get("/artist/{id}", handlers.GetArtistHandler(svc))

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "artist with specified id could not be found", responseError(t, rec))
	})
}
