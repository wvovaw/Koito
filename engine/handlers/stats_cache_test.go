package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/memkv"
)

func newTestCache(t *testing.T) *memkv.InMemoryStore {
	t.Helper()
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)
	return cache
}

// TestStatsCacheInvalidatedByListenMutations requests the same stats URL before
// and after adding and deleting a listen. StatsHandler caches for 30 minutes, so
// the second response only reflects the mutation if the cache was invalidated.
func TestStatsCacheInvalidatedByListenMutations(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	cache := newTestCache(t)

	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	now := time.Now().Unix()
	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 60)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks (artist_id, track_id, is_primary) VALUES (1, 1, 1)`))
	require.NoError(t, store.Exec(
		fmt.Sprintf(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (1, %d, 1, '')`, now-3600),
	))

	r := chi.NewRouter()
	r.Get("/stats", handlers.StatsHandler(newTestStatsService(store, cache)))
	svc := newTestCatalogService(store, cache)
	r.Post("/listens", handlers.SubmitListenWithIDHandler(svc))
	r.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(svc))

	getStats := func() handlers.StatsResponse {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stats?period=all_time&tz=UTC", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var stats handlers.StatsResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&stats))
		return stats
	}

	require.EqualValues(t, 1, getStats().ListenCount)

	t.Run("adding a listen invalidates stats", func(t *testing.T) {
		body := fmt.Sprintf(`{"track_id":1,"unix":%d}`, now-1800)
		req := httptest.NewRequest(http.MethodPost, "/listens", strings.NewReader(body))
		req = requestAsUser(req, 1)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusCreated, rec.Code)

		require.EqualValues(t, 2, getStats().ListenCount)
	})

	t.Run("deleting a listen invalidates stats", func(t *testing.T) {
		req := requestAsUser(httptest.NewRequest(http.MethodDelete, "/listens/1", nil), 1)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNoContent, rec.Code)

		require.EqualValues(t, 1, getStats().ListenCount)
	})
}

func TestStatsCachesAreIsolated(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	cacheA := newTestCache(t)
	cacheB := newTestCache(t)

	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	now := time.Now().Unix()
	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 60)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks (artist_id, track_id, is_primary) VALUES (1, 1, 1)`))
	require.NoError(t, store.Exec(
		fmt.Sprintf(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (1, %d, 1, '')`, now-3600),
	))

	getStats := func(r http.Handler) handlers.StatsResponse {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stats?period=all_time&tz=UTC", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var stats handlers.StatsResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&stats))
		return stats
	}

	rA := chi.NewRouter()
	rA.Get("/stats", handlers.StatsHandler(newTestStatsService(store, cacheA)))
	rA.Post("/listens", handlers.SubmitListenWithIDHandler(newTestCatalogService(store, cacheA)))
	rB := chi.NewRouter()
	rB.Get("/stats", handlers.StatsHandler(newTestStatsService(store, cacheB)))

	require.EqualValues(t, 1, getStats(rA).ListenCount)
	require.EqualValues(t, 1, getStats(rB).ListenCount)

	body := fmt.Sprintf(`{"track_id":1,"unix":%d}`, now-1800)
	req := requestAsUser(httptest.NewRequest(http.MethodPost, "/listens", strings.NewReader(body)), 1)
	rec := httptest.NewRecorder()
	rA.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	require.EqualValues(t, 2, getStats(rA).ListenCount)
	require.EqualValues(t, 1, getStats(rB).ListenCount, "invalidation in one cache must not clear another")
}
