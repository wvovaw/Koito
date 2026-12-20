package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func requestAsUser(r *http.Request, userID int32) *http.Request {
	ctx := context.WithValue(r.Context(), middleware.UserContextKey, &models.User{ID: userID})
	return r.WithContext(ctx)
}

// TestDeleteListenHandlers covers both delete routes: ids are user-scoped and
// the legacy track_id/unix route cannot remove another user's history.
func TestDeleteListenHandlers(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123), (2, 'two', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id, duration) VALUES (1, 1, 100)`))
	require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES
		(1, 1000, 1, ''),
		(1, 2000, 2, ''),
		(1, 3000, 1, '')`))

	cache := newTestCache(t)
	r := chi.NewRouter()
	r.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(newTestCatalogService(store, cache)))
	r.Delete("/listens", handlers.DeleteListenHandler(newTestCatalogService(store, cache)))

	do := func(method, target string, userID int32) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		req = requestAsUser(req, userID)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	t.Run("requires an authenticated user", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/listens/1", nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("invalid id is rejected", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, do(http.MethodDelete, "/listens/not-a-number", 1).Code)
	})

	t.Run("another user's listen cannot be deleted by id", func(t *testing.T) {
		// Listen 2 belongs to user 2; user 1's delete is a no-op, not an error.
		require.Equal(t, http.StatusNoContent, do(http.MethodDelete, "/listens/2", 1).Code)

		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM listens WHERE id = 2)`)
		require.NoError(t, err)
		require.True(t, exists)
	})

	t.Run("own listen can be deleted by id", func(t *testing.T) {
		require.Equal(t, http.StatusNoContent, do(http.MethodDelete, "/listens/1", 1).Code)

		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM listens WHERE id = 1)`)
		require.NoError(t, err)
		require.False(t, exists)

		// Deleting a missing listen is idempotent.
		require.Equal(t, http.StatusNoContent, do(http.MethodDelete, "/listens/1", 1).Code)
	})

	t.Run("another user's listen cannot be deleted by track and timestamp", func(t *testing.T) {
		// Listen 2 belongs to user 2 at unix 2000.
		require.Equal(t, http.StatusNoContent, do(http.MethodDelete, "/listens?track_id=1&unix=2000", 1).Code)

		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM listens WHERE id = 2)`)
		require.NoError(t, err)
		require.True(t, exists)
	})

	t.Run("legacy delete by own track and timestamp still works", func(t *testing.T) {
		require.Equal(t, http.StatusNoContent, do(http.MethodDelete, "/listens?track_id=1&unix=3000", 1).Code)

		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM listens WHERE id = 3)`)
		require.NoError(t, err)
		require.False(t, exists)
	})
}

func TestDeleteListenHandlerValidationAndErrors(t *testing.T) {
	store := newCatalogCRUDStore(t)
	r := chi.NewRouter()
	r.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(newTestCatalogService(store, nil)))
	r.Delete("/listens", handlers.DeleteListenHandler(newTestCatalogService(store, nil)))

	do := func(h http.Handler, method, target string, userID int32) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		if userID != 0 {
			req = requestAsUser(req, userID)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := do(r, http.MethodDelete, "/listens?track_id=1&unix=1000", 0)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "unauthorized", responseError(t, rec))

	for _, tc := range []struct {
		target string
		msg    string
	}{
		{target: "/listens?unix=1000", msg: "track_id must be provided"},
		{target: "/listens?track_id=x&unix=1000", msg: "invalid id"},
		{target: "/listens?track_id=1", msg: "unix timestamp must be provided"},
		{target: "/listens?track_id=1&unix=x", msg: "invalid unix timestamp"},
	} {
		rec := do(r, http.MethodDelete, tc.target, 1)
		require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
		require.Equal(t, tc.msg, responseError(t, rec))
	}

	failing := newTestCatalogService(failingCatalogStore{err: errors.New("store down")}, nil)
	failRouter := chi.NewRouter()
	failRouter.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(failing))
	failRouter.Delete("/listens", handlers.DeleteListenHandler(failing))

	rec = do(failRouter, http.MethodDelete, "/listens/1", 1)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "failed to delete listen", responseError(t, rec))

	rec = do(failRouter, http.MethodDelete, "/listens?track_id=1&unix=1000", 1)
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "failed to delete listen", responseError(t, rec))
}
