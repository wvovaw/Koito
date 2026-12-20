package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
)

type nowPlayingTestStore struct {
	ports.StatsRepository
	track *models.Track
	err   error
}

func (s nowPlayingTestStore) GetTrack(context.Context, db.GetTrackOpts) (*models.Track, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.track, nil
}

func TestNowPlayingHandler(t *testing.T) {
	do := func(store ports.StatsRepository, cache *memkv.InMemoryStore) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/now-playing", nil)
		handlers.NowPlayingHandler(newTestAnalyticsService(store, cache, nil)).ServeHTTP(rec, req)
		return rec
	}

	t.Run("idle omits track", func(t *testing.T) {
		cache := newTestCache(t)
		rec := do(nowPlayingTestStore{err: errors.New("store must not be called")}, cache)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var payload map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
		require.Equal(t, map[string]any{"currently_playing": false}, payload)
	})

	t.Run("playing includes track", func(t *testing.T) {
		cache := newTestCache(t)
		cache.Set("1", int32(42))
		rec := do(nowPlayingTestStore{track: &models.Track{ID: 42, Title: "Test Track"}}, cache)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response handlers.NowPlayingResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.True(t, response.CurrentlyPlaying)
		require.NotNil(t, response.Track)
		require.Equal(t, int32(42), response.Track.ID)
		require.Equal(t, "Test Track", response.Track.Title)
	})

	t.Run("caches are isolated", func(t *testing.T) {
		playing := newTestCache(t)
		playing.Set("1", int32(42))
		idle := newTestCache(t)

		rec := do(nowPlayingTestStore{err: errors.New("store must not be called")}, idle)
		require.Equal(t, http.StatusOK, rec.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
		require.Equal(t, map[string]any{"currently_playing": false}, payload)
	})

	t.Run("invalid cached value returns a single JSON error", func(t *testing.T) {
		cache := newTestCache(t)
		cache.Set("1", "bogus")
		rec := do(nowPlayingTestStore{err: errors.New("store must not be called")}, cache)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, "internal server error", response.Error)
	})

	t.Run("store error returns a single JSON error", func(t *testing.T) {
		cache := newTestCache(t)
		cache.Set("1", int32(42))
		rec := do(nowPlayingTestStore{err: errors.New("db down")}, cache)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		var response struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, "failed to fetch currently playing track from database", response.Error)
	})
}
