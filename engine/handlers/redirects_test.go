package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

type failingRedirectStore struct {
	ports.CatalogRepository
	err error
}

func (s failingRedirectStore) ListTrackRedirects(context.Context) ([]*models.TrackRedirect, error) {
	return nil, s.err
}

func (s failingRedirectStore) SetTrackRedirectEnabled(context.Context, int32, bool) error {
	return s.err
}

func (s failingRedirectStore) DeleteTrackRedirect(context.Context, int32) error {
	return s.err
}

func newRedirectsTestRouter(repo ports.CatalogRepository) http.Handler {
	svc := newTestCatalogService(repo, nil)
	r := chi.NewRouter()
	r.Get("/redirects", handlers.GetTrackRedirectsHandler(svc))
	r.Patch("/redirects/{id}", handlers.UpdateTrackRedirectHandler(svc))
	r.Delete("/redirects/{id}", handlers.DeleteTrackRedirectHandler(svc))
	return r
}

func TestTrackRedirectHandlerValidationAndErrors(t *testing.T) {
	do := func(r http.Handler, method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	t.Run("not found", func(t *testing.T) {
		r := newRedirectsTestRouter(newCatalogCRUDStore(t))

		rec := do(r, http.MethodPatch, "/redirects/1", `{"enabled":false}`)
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "redirect not found", responseError(t, rec))

		rec = do(r, http.MethodDelete, "/redirects/1", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "redirect not found", responseError(t, rec))
	})

	t.Run("validation", func(t *testing.T) {
		r := newRedirectsTestRouter(newCatalogCRUDStore(t))
		for _, tc := range []struct {
			method string
			target string
			body   string
		}{
			{method: http.MethodPatch, target: "/redirects/abc", body: `{"enabled":false}`},
			{method: http.MethodPatch, target: "/redirects/1", body: `{broken`},
			{method: http.MethodPatch, target: "/redirects/1", body: `{}`},
			{method: http.MethodDelete, target: "/redirects/abc"},
		} {
			rec := do(r, tc.method, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.method+" "+tc.target)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, responseError(t, rec))
		}
	})

	t.Run("store errors", func(t *testing.T) {
		r := newRedirectsTestRouter(failingRedirectStore{err: errors.New("store down")})

		rec := do(r, http.MethodGet, "/redirects", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to get redirects", responseError(t, rec))

		rec = do(r, http.MethodPatch, "/redirects/1", `{"enabled":true}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to update redirect", responseError(t, rec))

		rec = do(r, http.MethodDelete, "/redirects/1", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to delete redirect", responseError(t, rec))
	})
}

func TestTrackRedirectHandlers(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks(id, release_id) VALUES (1,1)`))
	require.NoError(t, store.Exec(`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (1, 'No Quarter', 'Canonical', 1)`))
	require.NoError(t, store.Exec(`
		INSERT INTO track_redirects (
			source_artist, source_title, source_album,
			display_artist, display_title, display_album,
			target_track_id, origin, enabled, created_at
		) VALUES ('tool', 'no quarter (salival)', '', 'Tool', 'No Quarter (salival)', '', 1, 'merge', 1, 100)`))

	r := chi.NewRouter()
	svc := newTestCatalogService(store, nil)
	r.Get("/redirects", handlers.GetTrackRedirectsHandler(svc))
	r.Patch("/redirects/{id}", handlers.UpdateTrackRedirectHandler(svc))
	r.Delete("/redirects/{id}", handlers.DeleteTrackRedirectHandler(svc))

	do := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodGet, "/redirects", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var list []*models.TrackRedirect
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&list))
	require.Len(t, list, 1)
	redirect := list[0]
	require.NotZero(t, redirect.ID)
	require.Equal(t, "No Quarter", redirect.TargetTitle)
	require.True(t, redirect.Enabled)

	rec = do(http.MethodPatch, "/redirects/"+itoa(redirect.ID), `{"enabled":false}`)
	require.Equal(t, http.StatusNoContent, rec.Code)

	rec = do(http.MethodGet, "/redirects", "")
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&list))
	require.Len(t, list, 1)
	require.False(t, list[0].Enabled)

	rec = do(http.MethodDelete, "/redirects/"+itoa(redirect.ID), "")
	require.Equal(t, http.StatusNoContent, rec.Code)

	rec = do(http.MethodGet, "/redirects", "")
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&list))
	require.Empty(t, list)
}

func TestMergeTracksHandlerCreatesRedirectWhenRequested(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO artists(id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks(id, release_id) VALUES (1,1),(2,1)`))
	require.NoError(t, store.Exec(`
		INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES
		(1, 'Target Title', 'Canonical', 1),
		(2, 'Source Title', 'Canonical', 1)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (1, 'Tool', 'Canonical', 1)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1,1,1),(1,2,1)`))
	require.NoError(t, store.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 1000, 1, '')`))

	cache := newTestCache(t)
	r := chi.NewRouter()
	r.Post("/track/{id}/merge", handlers.MergeTracksHandler(newTestCatalogService(store, cache)))

	req := httptest.NewRequest(http.MethodPost, "/track/1/merge", strings.NewReader(`{"merge_from_id":2,"create_redirect":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code)

	count, err := store.Count(`SELECT COUNT(*) FROM track_redirects WHERE source_title = 'source title' AND target_track_id = 1`)
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func itoa(v int32) string {
	if v == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
