package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type readHandlersTestRepo struct {
	ports.StatsRepository

	artistErr     error
	interestErr   error
	activityErr   error
	streakErr     error
	activity      []db.ListenActivityItem
	streak        int
	topArtistsErr error
	searchErr     error
	listensErr    error
}

func (r *readHandlersTestRepo) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return nil, r.artistErr
}

func (r *readHandlersTestRepo) GetInterest(context.Context, db.GetInterestOpts) ([]db.InterestBucket, error) {
	return nil, r.interestErr
}

func (r *readHandlersTestRepo) GetListenActivity(context.Context, db.ListenActivityOpts) ([]db.ListenActivityItem, error) {
	return r.activity, r.activityErr
}

func (r *readHandlersTestRepo) GetListenStreak(context.Context, db.ListenActivityOpts) (int, error) {
	return r.streak, r.streakErr
}

func (r *readHandlersTestRepo) GetTopArtistsPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	return nil, r.topArtistsErr
}

func (r *readHandlersTestRepo) SearchArtists(context.Context, string) ([]*models.Artist, error) {
	return nil, r.searchErr
}

func (r *readHandlersTestRepo) GetListensPaginated(context.Context, db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error) {
	return nil, r.listensErr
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
		require.Equal(t, http.StatusBadRequest, rec.Code)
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
		require.Equal(t, http.StatusBadRequest, rec.Code)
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
		require.Equal(t, http.StatusNotFound, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1/interest?buckets=x", nil))
		require.Equal(t, http.StatusBadRequest, rec.Code)

		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist/1/interest?buckets=5", nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}
