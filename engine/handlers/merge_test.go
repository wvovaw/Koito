package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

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

	r := chi.NewRouter()
	r.Post("/track/{id}/merge", handlers.MergeTracksHandler(store))

	memkv.Store.Set("stats_merge_probe", "stale", time.Minute)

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
	require.Equal(t, uint32(2), uint32(countListens(t, store, "track_id = 1")))
	require.Equal(t, uint32(1), uint32(countListens(t, store, "track_id = 2")))
	require.Equal(t, uint32(3), uint32(countListens(t, store, "1 = 1")))

	_, cached := memkv.Store.Get("stats_merge_probe")
	require.False(t, cached, "merge must invalidate cached stats")
}

func countListens(t *testing.T, store *sqlite.Sqlite, where string) int {
	t.Helper()
	count, err := store.Count(`SELECT COUNT(*) FROM listens WHERE ` + where)
	require.NoError(t, err)
	return int(count)
}
