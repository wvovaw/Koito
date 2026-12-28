package handlers_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
)

type swapErrorStore struct {
	ports.CatalogRepository
	err error
}

func (s swapErrorStore) SwapTrackTitleArtist(context.Context, db.SwapTrackTitleArtistOpts) error {
	return s.err
}

func newSwapHandlerRouter(repo ports.CatalogRepository) http.Handler {
	r := chi.NewRouter()
	r.Post("/track/{id}/swap", handlers.SwapTrackTitleArtistHandler(newTestCatalogService(repo, nil)))
	return r
}

func newSwapHandlerStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	statements := []string{
		`INSERT INTO users(id, username, password) VALUES (1, 'one', 0x123)`,
		`INSERT INTO artists(id) VALUES (1)`,
		`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (1, 'Song Name', 'Canonical', 1)`,
		`INSERT INTO releases(id) VALUES (1)`,
		`INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES (1, 'Album', 'Canonical', 1)`,
		`INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1)`,
		`INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 100)`,
		`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (1, 'Band Name', 'Canonical', 1)`,
		`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1)`,
	}
	for _, stmt := range statements {
		require.NoError(t, store.Exec(stmt))
	}
	return store
}

func swapRequest(r http.Handler, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestSwapTrackTitleArtistHandlerSuccess(t *testing.T) {
	t.Run("empty body clears musicbrainz id by default", func(t *testing.T) {
		store := newSwapHandlerStore(t)
		mbid := uuid.New()
		require.NoError(t, store.Exec(`UPDATE tracks SET musicbrainz_id = ? WHERE id = 1`, mbid.String()))

		rec := swapRequest(newSwapHandlerRouter(store), "/track/1/swap", "")
		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())

		track, err := store.GetTrack(context.Background(), db.GetTrackOpts{ID: 1})
		require.NoError(t, err)
		assert.Equal(t, "Song Name", track.Title)
		assert.Nil(t, track.MbzID)
	})

	t.Run("explicit clear_mbid false keeps musicbrainz id", func(t *testing.T) {
		store := newSwapHandlerStore(t)
		mbid := uuid.New()
		require.NoError(t, store.Exec(`UPDATE tracks SET musicbrainz_id = ? WHERE id = 1`, mbid.String()))

		rec := swapRequest(newSwapHandlerRouter(store), "/track/1/swap", `{"clear_mbid":false}`)
		require.Equal(t, http.StatusNoContent, rec.Code)

		track, err := store.GetTrack(context.Background(), db.GetTrackOpts{ID: 1})
		require.NoError(t, err)
		require.NotNil(t, track.MbzID)
		assert.Equal(t, mbid, *track.MbzID)
	})

	t.Run("empty json object clears musicbrainz id", func(t *testing.T) {
		store := newSwapHandlerStore(t)
		mbid := uuid.New()
		require.NoError(t, store.Exec(`UPDATE tracks SET musicbrainz_id = ? WHERE id = 1`, mbid.String()))

		rec := swapRequest(newSwapHandlerRouter(store), "/track/1/swap", `{}`)
		require.Equal(t, http.StatusNoContent, rec.Code)

		track, err := store.GetTrack(context.Background(), db.GetTrackOpts{ID: 1})
		require.NoError(t, err)
		assert.Nil(t, track.MbzID)
	})
}

func TestSwapTrackTitleArtistHandlerErrors(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		r := newSwapHandlerRouter(newSwapHandlerStore(t))
		for _, tc := range []struct {
			name   string
			target string
			body   string
		}{
			{name: "invalid id", target: "/track/abc/swap", body: ""},
			{name: "malformed body", target: "/track/1/swap", body: `{broken`},
			{name: "wrong field type", target: "/track/1/swap", body: `{"clear_mbid":"yes"}`},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := swapRequest(r, tc.target, tc.body)
				require.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.NotEmpty(t, responseError(t, rec))
			})
		}
	})

	t.Run("invalid input maps to bad request", func(t *testing.T) {
		repo := swapErrorStore{err: fmt.Errorf("same title: %w", db.ErrInvalidInput)}
		rec := swapRequest(newSwapHandlerRouter(repo), "/track/1/swap", "")
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "track needs a primary title and a different primary artist", responseError(t, rec))
	})

	t.Run("missing track maps to not found", func(t *testing.T) {
		rec := swapRequest(newSwapHandlerRouter(newSwapHandlerStore(t)), "/track/999/swap", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "track not found", responseError(t, rec))
	})

	t.Run("store errors are hidden", func(t *testing.T) {
		repo := swapErrorStore{err: errors.New("secret database detail")}
		rec := swapRequest(newSwapHandlerRouter(repo), "/track/1/swap", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to swap track title and artist", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "secret database detail")
	})
}
