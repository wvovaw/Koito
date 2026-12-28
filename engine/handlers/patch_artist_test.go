package handlers_test

import (
	"context"
	"database/sql"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
)

type patchArtistCaller struct {
	*mbz.MbzMockCaller
	mu      sync.Mutex
	calls   int
	respond func(call int, id uuid.UUID) (*mbz.MusicBrainzArtist, error)
}

func (c *patchArtistCaller) GetArtist(_ context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.mu.Lock()
	c.calls++
	call := c.calls
	c.mu.Unlock()
	return c.respond(call, id)
}

func newPatchArtistRouterWithStore(
	store *sqlite.Sqlite,
	caller ports.MusicBrainzCaller,
	state *application.ArtistResolutionBackfillState,
	lifecycle context.Context,
) http.Handler {
	svc := newTestCatalogServiceWithLifecycle(store, caller, state, lifecycle)
	r := chi.NewRouter()
	r.Patch("/artist/{id}", handlers.UpdateArtistHandler(svc))
	return r
}

func TestUpdateArtistHandlerBranches(t *testing.T) {
	mbid := "11111111-1111-1111-1111-111111111111"

	t.Run("fills country from MusicBrainz", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		caller := &patchArtistCaller{
			MbzMockCaller: &mbz.MbzMockCaller{},
			respond: func(_ int, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
				return &mbz.MusicBrainzArtist{ID: id.String(), Name: "Artist", Country: "JP"}, nil
			},
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		r := newPatchArtistRouterWithStore(store, caller, application.NewArtistResolutionBackfillState(), ctx)

		rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

		country, source, status, reason, mbzID := readArtistResolution(t, store, 1)
		assert.Equal(t, "JP", country.String)
		assert.Equal(t, "MusicBrainz", source.String)
		assert.Equal(t, "resolved", status)
		assert.False(t, reason.Valid)
		assert.Equal(t, mbid, mbzID.String)
	})

	t.Run("missing country needs review", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		caller := &patchArtistCaller{
			MbzMockCaller: &mbz.MbzMockCaller{},
			respond: func(_ int, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
				return &mbz.MusicBrainzArtist{ID: id.String(), Name: "Artist"}, nil
			},
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		r := newPatchArtistRouterWithStore(store, caller, application.NewArtistResolutionBackfillState(), ctx)

		rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

		country, source, status, reason, mbzID := readArtistResolution(t, store, 1)
		assert.False(t, country.Valid)
		assert.False(t, source.Valid)
		assert.Equal(t, "needs_review", status)
		assert.Equal(t, "no_country", reason.String)
		assert.Equal(t, mbid, mbzID.String)
	})

	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "not found", err: &ports.MusicBrainzError{NotFound: true, Status: "404 Not Found"}},
		{name: "bad request", err: &ports.MusicBrainzError{NotFound: true, Status: "400 Bad Request"}},
	} {
		t.Run("musicbrainz invalid mbid returns bad request without saving/"+tc.name, func(t *testing.T) {
			store := newCatalogCRUDStore(t)
			caller := &patchArtistCaller{
				MbzMockCaller: &mbz.MbzMockCaller{},
				respond: func(_ int, _ uuid.UUID) (*mbz.MusicBrainzArtist, error) {
					return nil, tc.err
				},
			}
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			r := newPatchArtistRouterWithStore(store, caller, application.NewArtistResolutionBackfillState(), ctx)

			rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "musicbrainz artist not found", responseError(t, rec))

			country, source, status, reason, mbzID := readArtistResolution(t, store, 1)
			assert.False(t, country.Valid)
			assert.False(t, source.Valid)
			assert.Equal(t, "pending", status)
			assert.False(t, reason.Valid)
			assert.False(t, mbzID.Valid)
		})
	}

	t.Run("transient error saves pending and backfills", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		caller := &patchArtistCaller{
			MbzMockCaller: &mbz.MbzMockCaller{},
			respond: func(call int, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
				if call == 1 {
					return nil, &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"}
				}
				return &mbz.MusicBrainzArtist{ID: id.String(), Name: "Artist", Country: "US"}, nil
			},
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		state := application.NewArtistResolutionBackfillState()
		r := newPatchArtistRouterWithStore(store, caller, state, ctx)

		rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

		_, _, status, _, mbzID := readArtistResolution(t, store, 1)
		assert.Equal(t, mbid, mbzID.String)
		assert.Equal(t, "pending", status)

		require.Eventually(t, func() bool {
			var current string
			err := store.QueryRow(`SELECT resolution_status FROM artists WHERE id = 1`).Scan(&current)
			return err == nil && current == "resolved"
		}, 2*time.Second, 5*time.Millisecond)
		require.Eventually(t, func() bool {
			return !state.Running()
		}, 2*time.Second, 5*time.Millisecond)

		country, source, status, reason, _ := readArtistResolution(t, store, 1)
		assert.Equal(t, "US", country.String)
		assert.Equal(t, "MusicBrainz", source.String)
		assert.Equal(t, "resolved", status)
		assert.False(t, reason.Valid)
	})
}

func TestUpdateArtistHandlerReportsMbidConflictOwner(t *testing.T) {
	store := newCatalogCRUDStore(t)
	caller := &patchArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		respond: func(_ int, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
			return &mbz.MusicBrainzArtist{ID: id.String(), Name: "Artist", Country: "US"}, nil
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r := newPatchArtistRouterWithStore(store, caller, application.NewArtistResolutionBackfillState(), ctx)
	mbid := "11111111-1111-1111-1111-111111111111"

	rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	rec = doCatalogRequest(r, http.MethodPatch, "/artist/2", `{"mbid":"`+mbid+`"}`)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"error":"musicbrainz id already in use","existing_artist":{"id":1,"name":"Artist"}}`, rec.Body.String())

	country, _, status, _, storedMbid := readArtistResolution(t, store, 2)
	assert.False(t, country.Valid)
	assert.Equal(t, "pending", status)
	assert.False(t, storedMbid.Valid)
}

func readArtistResolution(t *testing.T, store interface {
	QueryRow(query string, args ...any) *sql.Row
}, id int32) (sql.NullString, sql.NullString, string, sql.NullString, sql.NullString) {
	t.Helper()
	var country, source, reason, mbzID sql.NullString
	var status string
	require.NoError(t, store.QueryRow(
		`SELECT country, country_source, resolution_status, resolution_reason, musicbrainz_id FROM artists WHERE id = ?`,
		id,
	).Scan(&country, &source, &status, &reason, &mbzID))
	return country, source, status, reason, mbzID
}
