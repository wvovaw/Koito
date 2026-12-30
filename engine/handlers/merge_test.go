package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
)

type failingMergeArtistStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergeArtistStore) MergeArtists(context.Context, int32, int32, bool, bool) error {
	return s.err
}

type failingMergeAlbumStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergeAlbumStore) MergeAlbums(context.Context, int32, int32, bool) error {
	return s.err
}

func (s failingMergeAlbumStore) MergeAlbumsWithResult(
	context.Context, int32, int32, bool,
) (db.AlbumMergeResult, error) {
	return db.AlbumMergeResult{}, s.err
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

type okMergeStore struct {
	ports.CatalogRepository
}

func (okMergeStore) MergeArtists(context.Context, int32, int32, bool, bool) error { return nil }
func (okMergeStore) MergeAlbums(context.Context, int32, int32, bool) error        { return nil }
func (okMergeStore) MergeAlbumsWithResult(
	context.Context, int32, int32, bool,
) (db.AlbumMergeResult, error) {
	return db.AlbumMergeResult{}, nil
}
func (okMergeStore) MergeArtistsWithAlbumMerges(
	context.Context, int32, int32, bool, bool, []db.AlbumMergeSelection,
) (db.ArtistMergeResult, error) {
	return db.ArtistMergeResult{}, nil
}

func TestMergeHandlersValidation(t *testing.T) {
	tests := []struct {
		name    string
		route   string
		entity  string
		handler http.HandlerFunc
	}{
		{
			name:    "artists",
			route:   "/artist/{id}/merge",
			entity:  "artist",
			handler: handlers.MergeArtistsHandler(newTestCatalogService(failingMergeArtistStore{err: errors.New("store must not be called")}, nil)),
		},
		{
			name:    "albums",
			route:   "/album/{id}/merge",
			entity:  "album",
			handler: handlers.MergeAlbumsHandler(newTestCatalogService(failingMergeAlbumStore{err: errors.New("store must not be called")}, nil)),
		},
		{
			name:    "tracks",
			route:   "/track/{id}/merge",
			entity:  "track",
			handler: handlers.MergeTracksHandler(newTestCatalogService(failingMergeTrackStore{err: errors.New("store must not be called")}, nil)),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Post(tc.route, tc.handler)
			do := func(target, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				return rec
			}

			for _, body := range []string{"{broken", "{}", `{"merge_from_id":0}`} {
				rec := do("/"+tc.entity+"/1/merge", body)
				require.Equal(t, http.StatusBadRequest, rec.Code, body)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				var errResp map[string]string
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errResp))
				assert.NotEmpty(t, errResp["error"])
			}
			rec := do("/"+tc.entity+"/abc/merge", `{"merge_from_id":2}`)
			require.Equal(t, http.StatusBadRequest, rec.Code)
		})
	}

	t.Run("success artists and albums", func(t *testing.T) {
		svc := newTestCatalogService(okMergeStore{}, nil)
		r := chi.NewRouter()
		r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(svc))
		r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(svc))

		for _, target := range []string{"/artist/1/merge", "/album/1/merge"} {
			req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"merge_from_id":2,"replace_image":true}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusNoContent, rec.Code, target)
		}
	})
}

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

type recordingMergeArtistStore struct {
	ports.CatalogRepository
	fromID                       int32
	toID                         int32
	replaceImage                 bool
	transferMbid                 bool
	mergeArtistsC                int
	mergeArtistsWithAlbumMergesC int
	albumMerges                  []db.AlbumMergeSelection
	err                          error
}

func (s *recordingMergeArtistStore) MergeArtists(
	_ context.Context, fromID, toID int32, replaceImage, transferMbid bool,
) error {
	s.mergeArtistsC++
	s.fromID = fromID
	s.toID = toID
	s.replaceImage = replaceImage
	s.transferMbid = transferMbid
	return s.err
}

func (s *recordingMergeArtistStore) MergeArtistsWithAlbumMerges(
	_ context.Context, fromID, toID int32, replaceImage, transferMbid bool, selections []db.AlbumMergeSelection,
) (db.ArtistMergeResult, error) {
	s.mergeArtistsWithAlbumMergesC++
	s.fromID = fromID
	s.toID = toID
	s.replaceImage = replaceImage
	s.transferMbid = transferMbid
	s.albumMerges = selections
	return db.ArtistMergeResult{}, s.err
}

func TestMergeArtistsHandlerForwardsTransferMbid(t *testing.T) {
	store := &recordingMergeArtistStore{}
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(store, nil)))

	req := httptest.NewRequest(
		http.MethodPost,
		"/artist/1/merge",
		strings.NewReader(`{"merge_from_id":2,"replace_image":true,"transfer_mbid":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, 1, store.mergeArtistsC)
	assert.Zero(t, store.mergeArtistsWithAlbumMergesC)
	assert.Equal(t, int32(2), store.fromID)
	assert.Equal(t, int32(1), store.toID)
	assert.True(t, store.replaceImage)
	assert.True(t, store.transferMbid)

	invalid := &recordingMergeArtistStore{err: fmt.Errorf("transfer: %w", db.ErrInvalidInput)}
	r = chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(invalid, nil)))
	req = httptest.NewRequest(
		http.MethodPost,
		"/artist/1/merge",
		strings.NewReader(`{"merge_from_id":2,"transfer_mbid":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "source artist has no musicbrainz id to transfer", responseError(t, rec))
}

func TestMergeArtistsHandlerRejectsSelfMerge(t *testing.T) {
	store := &recordingMergeArtistStore{}
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(store, nil)))

	req := httptest.NewRequest(
		http.MethodPost,
		"/artist/7/merge",
		strings.NewReader(`{"merge_from_id":7}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "source and target artists must differ", responseError(t, rec))
	assert.Zero(t, store.mergeArtistsC)
}
