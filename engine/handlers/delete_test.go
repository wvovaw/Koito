package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

// TestDeleteListenByIDHandler covers the id-addressed delete route and checks
// that the legacy track_id/unix route keeps working for older clients.
func TestDeleteListenByIDHandler(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'test', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 100)`))
	require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (1, 1000, 1, '')`))

	r := chi.NewRouter()
	r.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(store))
	r.Delete("/listens", handlers.DeleteListenHandler(store))

	deleteByID := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/listens/"+id, nil))
		return rec
	}

	t.Run("invalid id is rejected", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, deleteByID("not-a-number").Code)
	})

	t.Run("delete by id", func(t *testing.T) {
		require.Equal(t, http.StatusNoContent, deleteByID("1").Code)

		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM listens WHERE id = 1)`)
		require.NoError(t, err)
		require.False(t, exists)

		// Deleting a missing listen is idempotent.
		require.Equal(t, http.StatusNoContent, deleteByID("1").Code)
	})

	t.Run("legacy delete by track and timestamp still works", func(t *testing.T) {
		require.NoError(t, store.Exec(
			`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (1, 2000, 1, '')`,
		))

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/listens?track_id=1&unix=2000", nil))
		require.Equal(t, http.StatusNoContent, rec.Code)

		count, err := store.Count(`SELECT COUNT(*) FROM listens`)
		require.NoError(t, err)
		require.Equal(t, 0, count)
	})
}
