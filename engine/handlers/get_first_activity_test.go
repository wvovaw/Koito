package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db/sqlite"
)

type firstActivityTestStore struct {
	ports.StatsRepository
	unix int64
	err  error
}

func (s firstActivityTestStore) GetFirstListenUnix(context.Context) (int64, error) {
	if s.err != nil {
		return 0, s.err
	}
	return s.unix, nil
}

func TestFirstActivityHandler(t *testing.T) {
	t.Run("success returns RFC3339 time", func(t *testing.T) {
		want := time.Unix(1700000000, 0).UTC()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/first-activity", nil)

		handlers.FirstActivityHandler(newTestAnalyticsService(firstActivityTestStore{unix: want.Unix()}, nil, nil)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response struct {
			Time time.Time `json:"time"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.True(t, response.Time.Equal(want))
	})

	t.Run("store error returns a single JSON error", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/first-activity", nil)

		handlers.FirstActivityHandler(newTestAnalyticsService(firstActivityTestStore{err: errors.New("db down")}, nil, nil)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, "failed to get first listen activity", response.Error)
	})

	t.Run("no listens returns a single JSON error", func(t *testing.T) {
		store, err := sqlite.NewInMemory()
		require.NoError(t, err)
		t.Cleanup(func() { store.Close(context.Background()) })

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/first-activity", nil)
		handlers.FirstActivityHandler(newTestAnalyticsService(store, nil, nil)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, "failed to get first listen activity", response.Error)
	})
}
