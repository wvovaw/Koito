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
	"github.com/gabehf/koito/internal/db/sqlite"
)

type failingMergeArtistStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergeArtistStore) MergeArtists(context.Context, int32, int32, bool) error {
	return s.err
}

type failingMergeAlbumStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergeAlbumStore) MergeAlbums(context.Context, int32, int32, bool) error {
	return s.err
}

type failingMergeTrackStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergeTrackStore) MergeTracks(context.Context, int32, int32, bool) (int64, error) {
	return 0, s.err
}

func TestMergeHandlersHideStoreErrors(t *testing.T) {
	cache := newTestCache(t)
	secret := errors.New("secret database detail")
	tests := []struct {
		name    string
		route   string
		target  string
		handler http.HandlerFunc
	}{
		{
			name:    "artists",
			route:   "/artist/{id}/merge",
			target:  "/artist/1/merge",
			handler: handlers.MergeArtistsHandler(newTestCatalogService(failingMergeArtistStore{err: secret}, cache)),
		},
		{
			name:    "albums",
			route:   "/album/{id}/merge",
			target:  "/album/1/merge",
			handler: handlers.MergeAlbumsHandler(newTestCatalogService(failingMergeAlbumStore{err: secret}, cache)),
		},
		{
			name:    "tracks",
			route:   "/track/{id}/merge",
			target:  "/track/1/merge",
			handler: handlers.MergeTracksHandler(newTestCatalogService(failingMergeTrackStore{err: secret}, cache)),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Post(tc.route, tc.handler)

			req := httptest.NewRequest(http.MethodPost, tc.target, strings.NewReader(`{"merge_from_id":2}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			var body struct {
				Error string `json:"error"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.NotEmpty(t, body.Error)
			assert.NotContains(t, rec.Body.String(), "secret database detail")
		})
	}
}

// TestMergeTracksHandlerReportsConflicts checks that a merge which cannot move
// every listen no longer succeeds silently: the response carries the conflict
// count and the colliding listens stay on the source track.
func TestMergeTracksHandlerReportsConflicts(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 100), (2, 1, 100)`))
	require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES
		(1, 1000, 1, ''),
		(2, 1000, 1, ''),
		(2, 2000, 1, '')`))

	cache := newTestCache(t)
	r := chi.NewRouter()
	r.Post("/track/{id}/merge", handlers.MergeTracksHandler(newTestCatalogService(store, cache)))

	cache.Set("stats_merge_probe", "stale", time.Minute)

	req := httptest.NewRequest(http.MethodPost, "/track/1/merge", strings.NewReader(`{"merge_from_id":2}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp handlers.MergeTracksResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	require.EqualValues(t, 1, resp.ConflictingListens)
	require.NotEmpty(t, resp.Message)

	// The non-conflicting listen moved to the target; the conflicting one was
	// preserved on the source track rather than dropped.
	require.Equal(t, uint32(2), countListens(t, store, "track_id = 1"))
	require.Equal(t, uint32(1), countListens(t, store, "track_id = 2"))
	require.Equal(t, uint32(3), countListens(t, store, "1 = 1"))

	_, cached := cache.Get("stats_merge_probe")
	require.False(t, cached, "merge must invalidate cached stats")
}

func countListens(t *testing.T, store *sqlite.Sqlite, where string) uint32 {
	t.Helper()
	count, err := store.Count(`SELECT COUNT(*) FROM listens WHERE ` + where)
	require.NoError(t, err)
	return uint32(count)
}
