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

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func newMergeHandlerSQLite(t *testing.T) (*sqlite.Sqlite, *application.CatalogService) {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(`INSERT INTO users (id, username, password) VALUES (1, 'one', 0x123)`))
	return store, newTestCatalogService(store, nil)
}

func seedMergeHandlerAlbum(
	t *testing.T,
	store *sqlite.Sqlite,
	title string,
	artistIDs []int32,
	trackTitles ...string,
) (int32, []int32) {
	t.Helper()
	ctx := context.Background()
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     title,
		ArtistIDs: artistIDs,
	})
	require.NoError(t, err)
	trackIDs := make([]int32, 0, len(trackTitles))
	for _, trackTitle := range trackTitles {
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     trackTitle,
			AlbumID:   album.ID,
			ArtistIDs: artistIDs,
		})
		require.NoError(t, err)
		trackIDs = append(trackIDs, track.ID)
	}
	return album.ID, trackIDs
}

func TestPreviewArtistMergeHandler(t *testing.T) {
	t.Run("returns preview structure", func(t *testing.T) {
		store, svc := newMergeHandlerSQLite(t)
		ctx := context.Background()
		sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source Artist"})
		require.NoError(t, err)
		targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target Artist"})
		require.NoError(t, err)

		sourceAlbumID, sourceTracks := seedMergeHandlerAlbum(
			t, store, "Shared Album", []int32{sourceArtist.ID}, "Track One", "Track Two",
		)
		targetAlbumID, _ := seedMergeHandlerAlbum(
			t, store, "Shared Album", []int32{targetArtist.ID}, "Track One", "Track Two",
		)

		r := chi.NewRouter()
		r.Get("/artist/{id}/merge-preview", handlers.PreviewArtistMergeHandler(svc))
		target := fmt.Sprintf(
			"/artist/%d/merge-preview?merge_from_id=%d",
			targetArtist.ID, sourceArtist.ID,
		)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		assert.Equal(t, "artist_merge", raw["mode"])
		assert.IsType(t, []any{}, raw["albums"])
		assert.IsType(t, []any{}, raw["pairs"])
		assert.IsType(t, []any{}, raw["components"])

		var preview albummerge.Preview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &preview))
		assert.Equal(t, albummerge.ModeArtistMerge, preview.Mode)
		assert.Equal(t, sourceArtist.ID, preview.Scope.SourceArtistID)
		assert.Equal(t, targetArtist.ID, preview.Scope.TargetArtistID)
		assert.Zero(t, preview.Scope.SourceAlbumID)
		assert.Zero(t, preview.Scope.TargetAlbumID)
		require.Len(t, preview.Albums, 2)
		require.Len(t, preview.Pairs, 1)
		require.Len(t, preview.Components, 1)

		pair := preview.Pairs[0]
		assert.Equal(t, sourceAlbumID, pair.SourceAlbumID)
		assert.Equal(t, targetAlbumID, pair.TargetAlbumID)
		assert.Equal(t, targetAlbumID, pair.SuggestedTargetID)
		assert.Equal(t, albummerge.TierA, pair.Tier)
		assert.True(t, pair.Preselected)
		assert.Equal(t, 100, pair.Confidence)
		assert.Equal(t, albummerge.TitleMatchRaw, pair.TitleMatch)
		assert.Equal(t, albummerge.TrackMatchExactMultitrack, pair.TrackMatch)
		require.Len(t, pair.MatchedTracks, 2)
		assert.Empty(t, pair.Warnings)

		component := preview.Components[0]
		assert.ElementsMatch(t, []int32{sourceAlbumID, targetAlbumID}, component.AlbumIDs)
		assert.Equal(t, targetAlbumID, component.SuggestedTargetID)
		assert.True(t, component.Preselected)
		require.Len(t, component.Merges, 1)
		assert.Equal(t, targetAlbumID, component.Merges[0].TargetAlbumID)

		byID := make(map[int32]albummerge.AlbumPreview, len(preview.Albums))
		for _, album := range preview.Albums {
			byID[album.ID] = album
		}
		require.Contains(t, byID, sourceAlbumID)
		assert.Equal(t, "Shared Album", byID[sourceAlbumID].Title)
		require.Len(t, byID[sourceAlbumID].Tracks, 2)
		assert.Equal(t, sourceTracks[0], byID[sourceAlbumID].Tracks[0].ID)
		assert.Nil(t, byID[sourceAlbumID].MusicBrainzID)
		assert.NotNil(t, byID[sourceAlbumID].Aliases)
	})

	t.Run("empty preview returns empty arrays", func(t *testing.T) {
		store, svc := newMergeHandlerSQLite(t)
		ctx := context.Background()
		sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source"})
		require.NoError(t, err)
		targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target"})
		require.NoError(t, err)

		r := chi.NewRouter()
		r.Get("/artist/{id}/merge-preview", handlers.PreviewArtistMergeHandler(svc))
		rec := httptest.NewRecorder()
		target := fmt.Sprintf(
			"/artist/%d/merge-preview?merge_from_id=%d",
			targetArtist.ID, sourceArtist.ID,
		)
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		albums, ok := raw["albums"].([]any)
		require.True(t, ok, "albums must be a JSON array, got %T", raw["albums"])
		assert.Empty(t, albums)
		pairs, ok := raw["pairs"].([]any)
		require.True(t, ok, "pairs must be a JSON array, got %T", raw["pairs"])
		assert.Empty(t, pairs)
		components, ok := raw["components"].([]any)
		require.True(t, ok, "components must be a JSON array, got %T", raw["components"])
		assert.Empty(t, components)
	})
}

func TestPreviewAlbumMergeHandler(t *testing.T) {
	t.Run("returns manual pair even when tier is hidden", func(t *testing.T) {
		store, svc := newMergeHandlerSQLite(t)
		ctx := context.Background()
		artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
		require.NoError(t, err)
		sourceAlbumID, _ := seedMergeHandlerAlbum(t, store, "Alpha", []int32{artist.ID}, "Track A")
		targetAlbumID, _ := seedMergeHandlerAlbum(t, store, "Beta", []int32{artist.ID}, "Track B")

		r := chi.NewRouter()
		r.Get("/album/{id}/merge-preview", handlers.PreviewAlbumMergeHandler(svc))
		target := fmt.Sprintf(
			"/album/%d/merge-preview?merge_from_id=%d",
			targetAlbumID, sourceAlbumID,
		)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		assert.Equal(t, "album_merge", raw["mode"])
		assert.IsType(t, []any{}, raw["albums"])
		assert.IsType(t, []any{}, raw["pairs"])
		assert.IsType(t, []any{}, raw["components"])

		var preview albummerge.Preview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &preview))
		assert.Equal(t, albummerge.ModeAlbumMerge, preview.Mode)
		assert.Equal(t, sourceAlbumID, preview.Scope.SourceAlbumID)
		assert.Equal(t, targetAlbumID, preview.Scope.TargetAlbumID)
		assert.Zero(t, preview.Scope.SourceArtistID)
		assert.Zero(t, preview.Scope.TargetArtistID)
		require.Len(t, preview.Albums, 2)
		require.Len(t, preview.Pairs, 1)
		require.Len(t, preview.Components, 1)

		pair := preview.Pairs[0]
		assert.Equal(t, sourceAlbumID, pair.SourceAlbumID)
		assert.Equal(t, targetAlbumID, pair.TargetAlbumID)
		assert.Equal(t, targetAlbumID, pair.SuggestedTargetID)
		assert.Equal(t, albummerge.TierHidden, pair.Tier)
		assert.Equal(t, 0, pair.Confidence)
		assert.False(t, pair.Preselected)

		component := preview.Components[0]
		assert.Equal(t, []int32{sourceAlbumID, targetAlbumID}, component.AlbumIDs)
		assert.Equal(t, targetAlbumID, component.SuggestedTargetID)
		assert.Equal(t, albummerge.TierHidden, component.Tier)
		assert.False(t, component.Preselected)
		require.Len(t, component.Merges, 1)
		assert.Equal(t, sourceAlbumID, component.Merges[0].SourceAlbumID)
		assert.Equal(t, targetAlbumID, component.Merges[0].TargetAlbumID)
	})
}

func TestPreviewMergeHandlersValidation(t *testing.T) {
	_, svc := newMergeHandlerSQLite(t)
	r := chi.NewRouter()
	r.Get("/artist/{id}/merge-preview", handlers.PreviewArtistMergeHandler(svc))
	r.Get("/album/{id}/merge-preview", handlers.PreviewAlbumMergeHandler(svc))

	tests := []struct {
		name   string
		target string
	}{
		{name: "artist missing merge_from_id", target: "/artist/1/merge-preview"},
		{name: "artist empty merge_from_id", target: "/artist/1/merge-preview?merge_from_id="},
		{name: "artist non-numeric merge_from_id", target: "/artist/1/merge-preview?merge_from_id=abc"},
		{name: "artist zero merge_from_id", target: "/artist/1/merge-preview?merge_from_id=0"},
		{name: "artist negative merge_from_id", target: "/artist/1/merge-preview?merge_from_id=-2"},
		{name: "artist equal ids", target: "/artist/5/merge-preview?merge_from_id=5"},
		{name: "artist zero target id", target: "/artist/0/merge-preview?merge_from_id=2"},
		{name: "artist negative target id", target: "/artist/-1/merge-preview?merge_from_id=2"},
		{name: "artist non-numeric target id", target: "/artist/abc/merge-preview?merge_from_id=2"},
		{name: "album missing merge_from_id", target: "/album/1/merge-preview"},
		{name: "album empty merge_from_id", target: "/album/1/merge-preview?merge_from_id="},
		{name: "album non-numeric merge_from_id", target: "/album/1/merge-preview?merge_from_id=abc"},
		{name: "album zero merge_from_id", target: "/album/1/merge-preview?merge_from_id=0"},
		{name: "album negative merge_from_id", target: "/album/1/merge-preview?merge_from_id=-2"},
		{name: "album equal ids", target: "/album/5/merge-preview?merge_from_id=5"},
		{name: "album zero target id", target: "/album/0/merge-preview?merge_from_id=2"},
		{name: "album negative target id", target: "/album/-1/merge-preview?merge_from_id=2"},
		{name: "album non-numeric target id", target: "/album/abc/merge-preview?merge_from_id=2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))

			require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, responseError(t, rec))
		})
	}
}

func TestPreviewMergeHandlersNotFound(t *testing.T) {
	store, svc := newMergeHandlerSQLite(t)
	ctx := context.Background()
	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	albumID, _ := seedMergeHandlerAlbum(t, store, "Album", []int32{artist.ID}, "Track")

	r := chi.NewRouter()
	r.Get("/artist/{id}/merge-preview", handlers.PreviewArtistMergeHandler(svc))
	r.Get("/album/{id}/merge-preview", handlers.PreviewAlbumMergeHandler(svc))

	tests := []struct {
		name      string
		target    string
		wantError string
	}{
		{
			name:      "artist missing target",
			target:    fmt.Sprintf("/artist/999999/merge-preview?merge_from_id=%d", artist.ID),
			wantError: "artist not found",
		},
		{
			name:      "artist missing source",
			target:    fmt.Sprintf("/artist/%d/merge-preview?merge_from_id=999999", artist.ID),
			wantError: "artist not found",
		},
		{
			name:      "album missing target",
			target:    fmt.Sprintf("/album/999999/merge-preview?merge_from_id=%d", albumID),
			wantError: "album not found",
		},
		{
			name:      "album missing source",
			target:    fmt.Sprintf("/album/%d/merge-preview?merge_from_id=999999", albumID),
			wantError: "album not found",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))

			require.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tc.wantError, responseError(t, rec))
		})
	}
}

type failingMergePreviewStore struct {
	ports.CatalogRepository
	err error
}

func (s failingMergePreviewStore) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return nil, s.err
}

func (s failingMergePreviewStore) ListAlbumMergeData(context.Context, db.AlbumMergeDataOpts) ([]*db.AlbumMergeData, error) {
	return nil, s.err
}

func TestPreviewMergeHandlersHideStoreErrors(t *testing.T) {
	secret := errors.New("secret database detail")
	svc := newTestCatalogService(failingMergePreviewStore{err: secret}, nil)
	r := chi.NewRouter()
	r.Get("/artist/{id}/merge-preview", handlers.PreviewArtistMergeHandler(svc))
	r.Get("/album/{id}/merge-preview", handlers.PreviewAlbumMergeHandler(svc))

	for _, target := range []string{
		"/artist/1/merge-preview?merge_from_id=2",
		"/album/1/merge-preview?merge_from_id=2",
	} {
		t.Run(target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, "failed to build merge preview", responseError(t, rec))
			assert.NotContains(t, rec.Body.String(), "secret database detail")
		})
	}
}

type recordingMergeAlbumStore struct {
	ports.CatalogRepository
	fromID       int32
	toID         int32
	replaceImage bool
	withResultC  int
	classicC     int
	err          error
}

func (s *recordingMergeAlbumStore) MergeAlbums(context.Context, int32, int32, bool) error {
	s.classicC++
	return errors.New("classic MergeAlbums must not be called")
}

func (s *recordingMergeAlbumStore) MergeAlbumsWithResult(
	_ context.Context, fromID, toID int32, replaceImage bool,
) (db.AlbumMergeResult, error) {
	s.withResultC++
	s.fromID = fromID
	s.toID = toID
	s.replaceImage = replaceImage
	return db.AlbumMergeResult{}, s.err
}

func TestMergeAlbumsHandlerUsesMergeEngine(t *testing.T) {
	store := &recordingMergeAlbumStore{}
	r := chi.NewRouter()
	r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(newTestCatalogService(store, nil)))

	req := httptest.NewRequest(
		http.MethodPost,
		"/album/1/merge",
		strings.NewReader(`{"merge_from_id":2,"replace_image":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	assert.Empty(t, rec.Body.String())
	assert.Equal(t, 1, store.withResultC)
	assert.Zero(t, store.classicC)
	assert.Equal(t, int32(2), store.fromID)
	assert.Equal(t, int32(1), store.toID)
	assert.True(t, store.replaceImage)
}

func TestMergeAlbumsHandlerErrorMapping(t *testing.T) {
	t.Run("self merge", func(t *testing.T) {
		store := &recordingMergeAlbumStore{}
		r := chi.NewRouter()
		r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(newTestCatalogService(store, nil)))

		req := httptest.NewRequest(http.MethodPost, "/album/7/merge", strings.NewReader(`{"merge_from_id":7}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "source and target albums must differ", responseError(t, rec))
		assert.Zero(t, store.withResultC)
	})

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid input",
			err:        fmt.Errorf("secret invalid detail: %w", application.ErrInvalidInput),
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid album merge request",
		},
		{
			name:       "not found",
			err:        fmt.Errorf("secret missing detail: %w", application.ErrNotFound),
			wantStatus: http.StatusNotFound,
			wantError:  "album not found",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &recordingMergeAlbumStore{err: tc.err}
			r := chi.NewRouter()
			r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(newTestCatalogService(store, nil)))

			req := httptest.NewRequest(http.MethodPost, "/album/1/merge", strings.NewReader(`{"merge_from_id":2}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tc.wantError, responseError(t, rec))
			assert.NotContains(t, rec.Body.String(), "secret")
		})
	}
}

func TestMergeArtistsHandlerWithAlbumMergesForwardsSelections(t *testing.T) {
	store := &recordingMergeArtistStore{}
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(store, nil)))

	body := `{
		"merge_from_id": 2,
		"replace_image": true,
		"transfer_mbid": true,
		"album_merges": [
			{"album_ids": [10, 11], "target_album_id": 11},
			{"album_ids": [12, 13, 14], "target_album_id": 13}
		]
	}`
	req := httptest.NewRequest(http.MethodPost, "/artist/1/merge", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	assert.Empty(t, rec.Body.String())
	assert.Equal(t, 1, store.mergeArtistsWithAlbumMergesC)
	assert.Zero(t, store.mergeArtistsC)
	assert.Equal(t, int32(2), store.fromID)
	assert.Equal(t, int32(1), store.toID)
	assert.True(t, store.replaceImage)
	assert.True(t, store.transferMbid)
	assert.Equal(t, []db.AlbumMergeSelection{
		{AlbumIDs: []int32{10, 11}, TargetAlbumID: 11},
		{AlbumIDs: []int32{12, 13, 14}, TargetAlbumID: 13},
	}, store.albumMerges)
}

func TestMergeArtistsHandlerEmptyAlbumMergesUsesClassicMerge(t *testing.T) {
	store := &recordingMergeArtistStore{}
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(store, nil)))

	req := httptest.NewRequest(
		http.MethodPost,
		"/artist/1/merge",
		strings.NewReader(`{"merge_from_id":2,"replace_image":true,"album_merges":[]}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, 1, store.mergeArtistsC)
	assert.Zero(t, store.mergeArtistsWithAlbumMergesC)
	assert.Equal(t, int32(2), store.fromID)
	assert.Equal(t, int32(1), store.toID)
	assert.True(t, store.replaceImage)
}

func TestMergeArtistsHandlerWithAlbumMergesMapsInvalidInput(t *testing.T) {
	store := &recordingMergeArtistStore{err: fmt.Errorf("secret invalid detail: %w", application.ErrInvalidInput)}
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(newTestCatalogService(store, nil)))

	req := httptest.NewRequest(
		http.MethodPost,
		"/artist/1/merge",
		strings.NewReader(`{"merge_from_id":2,"album_merges":[{"album_ids":[10,11],"target_album_id":11}]}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "invalid artist merge request", responseError(t, rec))
	assert.NotContains(t, rec.Body.String(), "secret")
}

type mergeArtistAlbumFixture struct {
	store              *sqlite.Sqlite
	svc                *application.CatalogService
	sourceArtistID     int32
	targetArtistID     int32
	sourceAlbumID      int32
	targetAlbumID      int32
	targetOtherAlbumID int32
	foreignAlbumID     int32
}

func newMergeArtistAlbumFixture(t *testing.T) mergeArtistAlbumFixture {
	t.Helper()
	store, svc := newMergeHandlerSQLite(t)
	ctx := context.Background()
	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source Artist"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target Artist"})
	require.NoError(t, err)
	foreignArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Foreign Artist"})
	require.NoError(t, err)

	sourceAlbumID, _ := seedMergeHandlerAlbum(
		t, store, "Shared Album", []int32{sourceArtist.ID}, "Track One", "Track Two",
	)
	targetAlbumID, _ := seedMergeHandlerAlbum(
		t, store, "Shared Album", []int32{targetArtist.ID}, "Track One", "Track Two",
	)
	targetOtherAlbumID, _ := seedMergeHandlerAlbum(
		t, store, "Other Album", []int32{targetArtist.ID}, "Other Track",
	)
	foreignAlbumID, _ := seedMergeHandlerAlbum(
		t, store, "Unrelated Album", []int32{foreignArtist.ID}, "Unrelated Track",
	)
	return mergeArtistAlbumFixture{
		store:              store,
		svc:                svc,
		sourceArtistID:     sourceArtist.ID,
		targetArtistID:     targetArtist.ID,
		sourceAlbumID:      sourceAlbumID,
		targetAlbumID:      targetAlbumID,
		targetOtherAlbumID: targetOtherAlbumID,
		foreignAlbumID:     foreignAlbumID,
	}
}

func TestMergeArtistsHandlerWithAlbumMergesMergesSelectedAlbums(t *testing.T) {
	fixture := newMergeArtistAlbumFixture(t)
	ctx := context.Background()
	r := chi.NewRouter()
	r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(fixture.svc))

	body := fmt.Sprintf(
		`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
		fixture.sourceArtistID, fixture.sourceAlbumID, fixture.targetAlbumID, fixture.targetAlbumID,
	)
	req := httptest.NewRequest(
		http.MethodPost,
		fmt.Sprintf("/artist/%d/merge", fixture.targetArtistID),
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	assert.Empty(t, rec.Body.String())

	_, err := fixture.store.GetArtist(ctx, db.GetArtistOpts{ID: fixture.sourceArtistID})
	require.ErrorIs(t, err, db.ErrNotFound)
	_, err = fixture.store.GetArtist(ctx, db.GetArtistOpts{ID: fixture.targetArtistID})
	require.NoError(t, err)
	_, err = fixture.store.GetAlbum(ctx, db.GetAlbumOpts{ID: fixture.sourceAlbumID})
	require.ErrorIs(t, err, db.ErrNotFound)
	merged, err := fixture.store.ListAlbumMergeData(ctx, db.AlbumMergeDataOpts{
		AlbumIDs: []int32{fixture.targetAlbumID},
	})
	require.NoError(t, err)
	require.Len(t, merged, 1)
	assert.Len(t, merged[0].Tracks, 2)
}

func TestMergeArtistsHandlerWithAlbumMergesValidation(t *testing.T) {
	tests := []struct {
		name     string
		buildReq func(f mergeArtistAlbumFixture) (target, body string)
	}{
		{
			name: "selection with one album",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.sourceArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d],"target_album_id":%d}]}`,
						f.targetArtistID, f.sourceAlbumID, f.sourceAlbumID,
					)
			},
		},
		{
			name: "target outside album_ids",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":999999}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.targetAlbumID,
					)
			},
		},
		{
			name: "duplicate album in selection",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.sourceAlbumID, f.targetAlbumID, f.targetAlbumID,
					)
			},
		},
		{
			name: "overlapping selections",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[`+
							`{"album_ids":[%d,%d],"target_album_id":%d},`+
							`{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID,
						f.sourceAlbumID, f.targetAlbumID, f.targetAlbumID,
						f.targetAlbumID, f.targetOtherAlbumID, f.targetOtherAlbumID,
					)
			},
		},
		{
			name: "target does not match preview suggested target",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.targetAlbumID, f.sourceAlbumID,
					)
			},
		},
		{
			name: "album outside preview scope",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.foreignAlbumID, f.foreignAlbumID,
					)
			},
		},
		{
			name: "self merge with album_merges",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.sourceArtistID),
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.targetAlbumID, f.targetAlbumID,
					)
			},
		},
		{
			name: "malformed album_merges payload",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(`{"merge_from_id":%d,"album_merges":{}}`, f.sourceArtistID)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newMergeArtistAlbumFixture(t)
			target, body := tc.buildReq(fixture)
			r := chi.NewRouter()
			r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(fixture.svc))

			req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.NotEmpty(t, responseError(t, rec))

			ctx := context.Background()
			_, err := fixture.store.GetArtist(ctx, db.GetArtistOpts{ID: fixture.sourceArtistID})
			require.NoError(t, err)
			_, err = fixture.store.GetAlbum(ctx, db.GetAlbumOpts{ID: fixture.sourceAlbumID})
			require.NoError(t, err)
			_, err = fixture.store.GetAlbum(ctx, db.GetAlbumOpts{ID: fixture.targetAlbumID})
			require.NoError(t, err)
		})
	}
}

func TestMergeArtistsHandlerWithAlbumMergesMissingArtists(t *testing.T) {
	tests := []struct {
		name      string
		buildReq  func(f mergeArtistAlbumFixture) (target, body string)
		wantError string
	}{
		{
			name: "missing target artist",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return "/artist/999999/merge",
					fmt.Sprintf(
						`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceArtistID, f.sourceAlbumID, f.targetAlbumID, f.targetAlbumID,
					)
			},
			wantError: "artist not found",
		},
		{
			name: "missing source artist",
			buildReq: func(f mergeArtistAlbumFixture) (string, string) {
				return fmt.Sprintf("/artist/%d/merge", f.targetArtistID),
					fmt.Sprintf(
						`{"merge_from_id":999999,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
						f.sourceAlbumID, f.targetAlbumID, f.targetAlbumID,
					)
			},
			wantError: "artist not found",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newMergeArtistAlbumFixture(t)
			target, body := tc.buildReq(fixture)
			r := chi.NewRouter()
			r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(fixture.svc))

			req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, tc.wantError, responseError(t, rec))
		})
	}
}
