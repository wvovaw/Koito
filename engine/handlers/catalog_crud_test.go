package handlers_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
)

type failingCatalogStore struct {
	ports.CatalogRepository
	err error
}

func (s failingCatalogStore) SaveArtistAliases(context.Context, int32, []string, string) error {
	return s.err
}

func (s failingCatalogStore) UpdateArtist(context.Context, db.UpdateArtistOpts) error {
	return s.err
}

func (s failingCatalogStore) SetPrimaryArtistAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) SetPrimaryAlbumArtist(context.Context, int32, int32, bool) error {
	return s.err
}

func (s failingCatalogStore) SetPrimaryTrackArtist(context.Context, int32, int32, bool) error {
	return s.err
}

func (s failingCatalogStore) DeleteArtist(context.Context, int32) error {
	return s.err
}

func (s failingCatalogStore) DeleteArtistAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) SaveAlbumAliases(context.Context, int32, []string, string) error {
	return s.err
}

func (s failingCatalogStore) UpdateAlbum(context.Context, db.UpdateAlbumOpts) error {
	return s.err
}

func (s failingCatalogStore) SetPrimaryAlbumAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) DeleteAlbum(context.Context, int32) error {
	return s.err
}

func (s failingCatalogStore) DeleteAlbumAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) SaveTrackAliases(context.Context, int32, []string, string) error {
	return s.err
}

func (s failingCatalogStore) UpdateTrack(context.Context, db.UpdateTrackOpts) error {
	return s.err
}

func (s failingCatalogStore) SetPrimaryTrackAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) DeleteTrack(context.Context, int32) error {
	return s.err
}

func (s failingCatalogStore) DeleteTrackAlias(context.Context, int32, string) error {
	return s.err
}

func (s failingCatalogStore) SaveListen(context.Context, db.SaveListenOpts) error {
	return s.err
}

func (s failingCatalogStore) PurgeAllData(context.Context) error {
	return s.err
}

func (s failingCatalogStore) DeleteListen(context.Context, int32, int32, time.Time) error {
	return s.err
}

func (s failingCatalogStore) DeleteListenByID(context.Context, int32, int32) error {
	return s.err
}

func newCatalogCRUDStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	statements := []string{
		`INSERT INTO users(id, username, password) VALUES (1, 'one', 0x123)`,
		`INSERT INTO artists(id) VALUES (1), (2)`,
		`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES
			(1, 'Artist', 'Canonical', 1), (1, 'Alias', 'Manual', 0), (2, 'Other Artist', 'Canonical', 1)`,
		`INSERT INTO releases(id) VALUES (1)`,
		`INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES
			(1, 'Album', 'Canonical', 1), (1, 'Alias', 'Manual', 0)`,
		`INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 100)`,
		`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES
			(1, 'Track', 'Canonical', 1), (1, 'Alias', 'Manual', 0)`,
		`INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1)`,
		`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (1, 1, 1)`,
	}
	for _, stmt := range statements {
		require.NoError(t, store.Exec(stmt))
	}
	return store
}

type defaultCountryCaller struct {
	*mbz.MbzMockCaller
}

func (c defaultCountryCaller) GetArtist(_ context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	return &mbz.MusicBrainzArtist{ID: id.String(), Name: "Artist", Country: "US"}, nil
}

func newCatalogCRUDRouter(repo ports.CatalogRepository) http.Handler {
	svc := newTestCatalogServiceWithMBZ(repo, nil, defaultCountryCaller{MbzMockCaller: &mbz.MbzMockCaller{}})
	r := chi.NewRouter()
	r.Delete("/artist/{id}", handlers.DeleteArtistHandler(svc))
	r.Delete("/artist/{id}/aliases", handlers.DeleteArtistAliasHandler(svc))
	r.Post("/artist/{id}/aliases", handlers.CreateArtistAliasHandler(svc))
	r.Patch("/artist/{id}", handlers.UpdateArtistHandler(svc))
	r.Patch("/artist/{id}/aliases/primary", handlers.SetPrimaryArtistAliasHandler(svc))

	r.Delete("/album/{id}", handlers.DeleteAlbumHandler(svc))
	r.Delete("/album/{id}/aliases", handlers.DeleteAlbumAliasHandler(svc))
	r.Post("/album/{id}/aliases", handlers.CreateAlbumAliasHandler(svc))
	r.Patch("/album/{id}", handlers.UpdateAlbumHandler(svc))
	r.Patch("/album/{id}/aliases/primary", handlers.SetPrimaryAlbumAliasHandler(svc))
	r.Patch("/album/{id}/artists/{artist_id}", handlers.SetPrimaryAlbumArtistHandler(svc))

	r.Delete("/track/{id}", handlers.DeleteTrackHandler(svc))
	r.Delete("/track/{id}/aliases", handlers.DeleteTrackAliasHandler(svc))
	r.Delete("/track/{id}/artists/{artist_id}", handlers.DeleteTrackArtistHandler(svc))
	r.Post("/track/{id}/aliases", handlers.CreateTrackAliasHandler(svc))
	r.Post("/track/{id}/artists", handlers.AddTrackArtistsHandler(svc))
	r.Patch("/track/{id}", handlers.UpdateTrackHandler(svc))
	r.Patch("/track/{id}/aliases/primary", handlers.SetPrimaryTrackAliasHandler(svc))
	r.Patch("/track/{id}/artists/{artist_id}", handlers.SetPrimaryTrackArtistHandler(svc))

	r.Post("/listens", handlers.SubmitListenWithIDHandler(svc))
	r.Delete("/data", handlers.PurgeAllDataHandler(svc))
	return r
}

func doCatalogRequest(r http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestCatalogAliasHandlers(t *testing.T) {
	kinds := []struct {
		name   string
		path   string
		table  string
		keyCol string
	}{
		{name: "artist", path: "artist", table: "artist_aliases", keyCol: "artist_id"},
		{name: "album", path: "album", table: "release_aliases", keyCol: "release_id"},
		{name: "track", path: "track", table: "track_aliases", keyCol: "track_id"},
	}
	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			base := "/" + kind.path + "/1/aliases"

			t.Run("create", func(t *testing.T) {
				store := newCatalogCRUDStore(t)
				r := newCatalogCRUDRouter(store)
				rec := doCatalogRequest(r, http.MethodPost, base, `{"alias":"Created"}`)
				require.Equal(t, http.StatusCreated, rec.Code)
				assert.Empty(t, rec.Body.String())
				exists, err := store.RowExists(
					fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE %s = 1 AND alias = 'Created')`, kind.table, kind.keyCol),
				)
				require.NoError(t, err)
				assert.True(t, exists)

				for _, tc := range []struct {
					target string
					body   string
				}{
					{target: "/" + kind.path + "/abc/aliases", body: `{"alias":"x"}`},
					{target: base, body: `{broken`},
					{target: base, body: `{}`},
					{target: base, body: `{"alias":""}`},
				} {
					rec := doCatalogRequest(r, http.MethodPost, tc.target, tc.body)
					require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
					assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				}
			})

			t.Run("delete", func(t *testing.T) {
				store := newCatalogCRUDStore(t)
				r := newCatalogCRUDRouter(store)
				require.NoError(t, store.Exec(
					fmt.Sprintf(`INSERT INTO %s(%s, alias, source, is_primary) VALUES (1, 'Created', 'Manual', 0)`, kind.table, kind.keyCol),
				))
				rec := doCatalogRequest(r, http.MethodDelete, base, `{"alias":"Created"}`)
				require.Equal(t, http.StatusNoContent, rec.Code)
				exists, err := store.RowExists(
					fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE %s = 1 AND alias = 'Created')`, kind.table, kind.keyCol),
				)
				require.NoError(t, err)
				assert.False(t, exists)

				for _, tc := range []struct {
					target string
					body   string
				}{
					{target: "/" + kind.path + "/abc/aliases", body: `{"alias":"x"}`},
					{target: base, body: `{broken`},
					{target: base, body: `{}`},
				} {
					rec := doCatalogRequest(r, http.MethodDelete, tc.target, tc.body)
					require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
				}
			})

			t.Run("set primary", func(t *testing.T) {
				store := newCatalogCRUDStore(t)
				r := newCatalogCRUDRouter(store)
				rec := doCatalogRequest(r, http.MethodPatch, base+"/primary", `{"alias":"Alias"}`)
				require.Equal(t, http.StatusNoContent, rec.Code)
				exists, err := store.RowExists(
					fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE %s = 1 AND alias = 'Alias' AND is_primary = 1)`, kind.table, kind.keyCol),
				)
				require.NoError(t, err)
				assert.True(t, exists)

				for _, tc := range []struct {
					target string
					body   string
				}{
					{target: "/" + kind.path + "/abc/aliases/primary", body: `{"alias":"Alias"}`},
					{target: base + "/primary", body: `{broken`},
					{target: base + "/primary", body: `{}`},
				} {
					rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
					require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
				}
			})

			t.Run("store errors return 500", func(t *testing.T) {
				failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
				tests := []struct {
					method string
					target string
					body   string
				}{
					{method: http.MethodPost, target: base, body: `{"alias":"New"}`},
					{method: http.MethodDelete, target: base, body: `{"alias":"Alias"}`},
					{method: http.MethodPatch, target: base + "/primary", body: `{"alias":"Alias"}`},
				}
				for _, tc := range tests {
					rec := doCatalogRequest(failing, tc.method, tc.target, tc.body)
					require.Equal(t, http.StatusInternalServerError, rec.Code, tc.method)
					assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
					assert.NotEmpty(t, responseError(t, rec))
				}
			})
		})
	}
}

func TestCatalogUpdateHandlers(t *testing.T) {
	mbid := "11111111-1111-1111-1111-111111111111"

	t.Run("artist", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM artists WHERE id = 1 AND musicbrainz_id = ?)`, mbid)
		require.NoError(t, err)
		assert.True(t, exists)

		for _, tc := range []struct {
			target string
			body   string
		}{
			{target: "/artist/abc", body: `{"mbid":"` + mbid + `"}`},
			{target: "/artist/1", body: `{broken`},
			{target: "/artist/1", body: ``},
			{target: "/artist/1", body: `{}`},
			{target: "/artist/1", body: `{"mbid":"not-a-uuid"}`},
		} {
			rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.target+" "+tc.body)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, responseError(t, rec))
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPatch, "/artist/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to update artist", responseError(t, rec))
	})

	t.Run("album", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPatch, "/album/1", `{"mbid":"`+mbid+`","is_various_artists":true}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = 1 AND musicbrainz_id = ? AND various_artists = 1)`, mbid)
		require.NoError(t, err)
		assert.True(t, exists)

		rec = doCatalogRequest(r, http.MethodPatch, "/album/1", `{"is_various_artists":false}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err = store.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = 1 AND various_artists = 0)`)
		require.NoError(t, err)
		assert.True(t, exists)

		for _, tc := range []struct {
			target string
			body   string
		}{
			{target: "/album/abc", body: `{"is_various_artists":true}`},
			{target: "/album/1", body: `{broken`},
			{target: "/album/1", body: ``},
			{target: "/album/1", body: `{}`},
			{target: "/album/1", body: `{"mbid":"not-a-uuid"}`},
		} {
			rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.target+" "+tc.body)
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPatch, "/album/1", `{"is_various_artists":true}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to update album", responseError(t, rec))
	})

	t.Run("track", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPatch, "/track/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id = 1 AND musicbrainz_id = ?)`, mbid)
		require.NoError(t, err)
		assert.True(t, exists)

		for _, tc := range []struct {
			target string
			body   string
		}{
			{target: "/track/abc", body: `{"mbid":"` + mbid + `"}`},
			{target: "/track/1", body: `{broken`},
			{target: "/track/1", body: ``},
			{target: "/track/1", body: `{}`},
			{target: "/track/1", body: `{"mbid":"not-a-uuid"}`},
		} {
			rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.target+" "+tc.body)
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPatch, "/track/1", `{"mbid":"`+mbid+`"}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to update track", responseError(t, rec))
	})
}

func TestCatalogDeleteHandlers(t *testing.T) {
	kinds := []struct {
		name  string
		path  string
		table string
	}{
		{name: "artist", path: "artist", table: "artists"},
		{name: "album", path: "album", table: "releases"},
		{name: "track", path: "track", table: "tracks"},
	}
	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			store := newCatalogCRUDStore(t)
			r := newCatalogCRUDRouter(store)

			rec := doCatalogRequest(r, http.MethodDelete, "/"+kind.path+"/1", "")
			require.Equal(t, http.StatusNoContent, rec.Code)
			exists, err := store.RowExists(fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE id = 1)`, kind.table))
			require.NoError(t, err)
			assert.False(t, exists)

			rec = doCatalogRequest(r, http.MethodDelete, "/"+kind.path+"/abc", "")
			require.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

			failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
			rec = doCatalogRequest(failing, http.MethodDelete, "/"+kind.path+"/1", "")
			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "failed to delete "+kind.name, responseError(t, rec))
		})
	}
}

func TestCatalogTrackArtistHandlers(t *testing.T) {
	t.Run("set primary album artist", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPatch, "/album/1/artists/1", `{"is_primary":false}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM artist_releases WHERE artist_id = 1 AND release_id = 1 AND is_primary = 0)`)
		require.NoError(t, err)
		assert.True(t, exists)

		rec = doCatalogRequest(r, http.MethodPatch, "/album/1/artists/1", `{"is_primary":true}`)
		require.Equal(t, http.StatusNoContent, rec.Code)

		for _, tc := range []struct {
			target string
			body   string
		}{
			{target: "/album/abc/artists/1", body: `{"is_primary":true}`},
			{target: "/album/1/artists/abc", body: `{"is_primary":true}`},
			{target: "/album/1/artists/1", body: `{broken`},
			{target: "/album/1/artists/1", body: `{}`},
		} {
			rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPatch, "/album/1/artists/1", `{"is_primary":true}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to set primary album artist", responseError(t, rec))
	})

	t.Run("set primary track artist", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPatch, "/track/1/artists/1", `{"is_primary":false}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM artist_tracks WHERE artist_id = 1 AND track_id = 1 AND is_primary = 0)`)
		require.NoError(t, err)
		assert.True(t, exists)

		for _, tc := range []struct {
			target string
			body   string
		}{
			{target: "/track/abc/artists/1", body: `{"is_primary":true}`},
			{target: "/track/1/artists/abc", body: `{"is_primary":true}`},
			{target: "/track/1/artists/1", body: `{broken`},
			{target: "/track/1/artists/1", body: `{}`},
		} {
			rec := doCatalogRequest(r, http.MethodPatch, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.target)
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPatch, "/track/1/artists/1", `{"is_primary":true}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to set primary track artist", responseError(t, rec))
	})

	t.Run("add and remove track artists", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		rec := doCatalogRequest(r, http.MethodPost, "/track/1/artists", `{"artist_ids":[2]}`)
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM artist_tracks WHERE artist_id = 2 AND track_id = 1)`)
		require.NoError(t, err)
		assert.True(t, exists)

		rec = doCatalogRequest(r, http.MethodDelete, "/track/1/artists/2", "")
		require.Equal(t, http.StatusNoContent, rec.Code)
		exists, err = store.RowExists(`SELECT EXISTS (SELECT 1 FROM artist_tracks WHERE artist_id = 2 AND track_id = 1)`)
		require.NoError(t, err)
		assert.False(t, exists)

		for _, tc := range []struct {
			method string
			target string
			body   string
		}{
			{method: http.MethodPost, target: "/track/abc/artists", body: `{"artist_ids":[2]}`},
			{method: http.MethodPost, target: "/track/1/artists", body: `{broken`},
			{method: http.MethodPost, target: "/track/1/artists", body: `{}`},
			{method: http.MethodPost, target: "/track/1/artists", body: `{"artist_ids":[]}`},
			{method: http.MethodDelete, target: "/track/abc/artists/2"},
			{method: http.MethodDelete, target: "/track/1/artists/abc"},
		} {
			rec := doCatalogRequest(r, tc.method, tc.target, tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, tc.method+" "+tc.target)
		}

		failing := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec = doCatalogRequest(failing, http.MethodPost, "/track/1/artists", `{"artist_ids":[2]}`)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to add artists to track", responseError(t, rec))

		rec = doCatalogRequest(failing, http.MethodDelete, "/track/1/artists/2", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "failed to remove artist from track", responseError(t, rec))
	})
}

func TestSubmitListenHandlerValidationAndErrors(t *testing.T) {
	newRouter := func(repo ports.CatalogRepository) http.Handler {
		r := chi.NewRouter()
		r.Post("/listens", handlers.SubmitListenWithIDHandler(newTestCatalogService(repo, nil)))
		return r
	}
	send := func(r http.Handler, body string, userID int32) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/listens", strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if userID != 0 {
			req = requestAsUser(req, userID)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	t.Run("unauthorized", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		rec := send(newRouter(store), `{"track_id":1,"unix":1000}`, 0)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "unauthorized", responseError(t, rec))
	})

	t.Run("invalid body and fields", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newRouter(store)
		for _, body := range []string{"", "{broken", "{}", `{"track_id":1}`, `{"unix":1000}`, `{"track_id":0,"unix":1000}`} {
			rec := send(r, body, 1)
			require.Equal(t, http.StatusBadRequest, rec.Code, body)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, "track_id and unix (timestamp) must be provided", responseError(t, rec))
		}
		count, err := store.Count(`SELECT COUNT(*) FROM listens`)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("future timestamp", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		body := fmt.Sprintf(`{"track_id":1,"unix":%d}`, time.Now().Add(time.Hour).Unix())
		rec := send(newRouter(store), body, 1)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "invalid timestamp", responseError(t, rec))
	})

	t.Run("success uses default client", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		listenedAt := time.Now().Add(-time.Hour).Unix()
		body := fmt.Sprintf(`{"track_id":1,"unix":%d}`, listenedAt)
		rec := send(newRouter(store), body, 1)
		require.Equal(t, http.StatusCreated, rec.Code)
		assert.Empty(t, rec.Body.String())

		var client string
		var userID int32
		require.NoError(t, store.QueryRow(
			`SELECT client, user_id FROM listens WHERE track_id = 1 AND listened_at = ?`, listenedAt,
		).Scan(&client, &userID))
		assert.Equal(t, "Koito Web UI", client)
		assert.Equal(t, int32(1), userID)
	})

	t.Run("store error", func(t *testing.T) {
		r := newRouter(failingCatalogStore{err: errors.New("store down")})
		body := fmt.Sprintf(`{"track_id":1,"unix":%d}`, time.Now().Add(-time.Hour).Unix())
		rec := send(r, body, 1)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "failed to submit listen", responseError(t, rec))
	})
}

func TestPurgeAllDataHandler(t *testing.T) {
	t.Run("success clears catalog and listens", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		require.NoError(t, store.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 1000, 1, '')`))

		rec := doCatalogRequest(newCatalogCRUDRouter(store), http.MethodDelete, "/data", "")
		require.Equal(t, http.StatusNoContent, rec.Code)

		for _, table := range []string{"listens", "tracks", "releases", "artists"} {
			count, err := store.Count("SELECT COUNT(*) FROM " + table)
			require.NoError(t, err)
			assert.Zero(t, count, table)
		}
	})

	t.Run("store error returns 500", func(t *testing.T) {
		r := newCatalogCRUDRouter(failingCatalogStore{err: errors.New("store down")})
		rec := doCatalogRequest(r, http.MethodDelete, "/data", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "failed to purge data", responseError(t, rec))
	})
}

func TestCatalogMutationNotFoundAndConflictHandlers(t *testing.T) {
	mbid := "11111111-1111-1111-1111-111111111111"

	t.Run("missing entities return 404", func(t *testing.T) {
		store := newCatalogCRUDStore(t)
		r := newCatalogCRUDRouter(store)

		cases := []struct {
			name   string
			method string
			target string
			body   string
			msg    string
		}{
			{name: "delete artist", method: http.MethodDelete, target: "/artist/999", msg: "artist not found"},
			{name: "delete album", method: http.MethodDelete, target: "/album/999", msg: "album not found"},
			{name: "delete track", method: http.MethodDelete, target: "/track/999", msg: "track not found"},
			{name: "delete artist alias", method: http.MethodDelete, target: "/artist/1/aliases", body: `{"alias":"Missing"}`, msg: "alias not found"},
			{name: "set primary artist alias", method: http.MethodPatch, target: "/artist/1/aliases/primary", body: `{"alias":"Missing"}`, msg: "alias not found"},
			{name: "update artist", method: http.MethodPatch, target: "/artist/999", body: `{"mbid":"` + mbid + `"}`, msg: "artist not found"},
			{name: "update album", method: http.MethodPatch, target: "/album/999", body: `{"mbid":"` + mbid + `"}`, msg: "album not found"},
			{name: "update track", method: http.MethodPatch, target: "/track/999", body: `{"mbid":"` + mbid + `"}`, msg: "track not found"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := doCatalogRequest(r, tc.method, tc.target, tc.body)
				require.Equal(t, http.StatusNotFound, rec.Code)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.Equal(t, tc.msg, responseError(t, rec))
			})
		}
	})

	t.Run("duplicate musicbrainz ids return 409", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			path string
		}{
			{name: "artist", path: "artist"},
			{name: "album", path: "album"},
			{name: "track", path: "track"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				store := newCatalogCRUDStore(t)
				r := newCatalogCRUDRouter(store)
				switch tc.path {
				case "album":
					require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES (2)`))
					require.NoError(t, store.Exec(`INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES (2, 'Second', 'Canonical', 1)`))
				case "track":
					require.NoError(t, store.Exec(`INSERT INTO tracks(id, release_id, duration) VALUES (2, 1, 100)`))
					require.NoError(t, store.Exec(`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (2, 'Second', 'Canonical', 1)`))
				}
				rec := doCatalogRequest(r, http.MethodPatch, "/"+tc.path+"/1", `{"mbid":"`+mbid+`"}`)
				require.Equal(t, http.StatusNoContent, rec.Code)
				rec = doCatalogRequest(r, http.MethodPatch, "/"+tc.path+"/2", `{"mbid":"`+mbid+`"}`)
				require.Equal(t, http.StatusConflict, rec.Code)
				assert.Equal(t, "musicbrainz id already in use", responseError(t, rec))
			})
		}
	})
}

func TestMergeHandlersNotFound(t *testing.T) {
	store := newCatalogCRUDStore(t)
	svc := newTestCatalogService(store, nil)
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(svc))
	r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(svc))
	r.Post("/track/{id}/merge", handlers.MergeTracksHandler(svc))

	for _, tc := range []struct {
		name   string
		target string
		msg    string
	}{
		{name: "artist", target: "/artist/1/merge", msg: "artist not found"},
		{name: "album", target: "/album/1/merge", msg: "album not found"},
		{name: "track", target: "/track/1/merge", msg: "track not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doCatalogRequest(r, http.MethodPost, tc.target, `{"merge_from_id":999}`)
			require.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, tc.msg, responseError(t, rec))
		})
	}
}
