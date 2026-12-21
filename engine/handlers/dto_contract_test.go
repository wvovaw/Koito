package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

// These tests lock the HTTP wire shape to the DTO layer rather than domain or
// database structs, including normalization of nil collections to [].
func TestReadHandlersDTOJSONContract(t *testing.T) {
	ts := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	repo := &readHandlersTestRepo{
		artist: &models.Artist{ID: 1, Name: "Artist"},
		album:  &models.Album{ID: 2, Title: "Album"},
		track:  &models.Track{ID: 3, Title: "Track"},
		listens: &db.PaginatedResponse[*models.Listen]{
			Items: []*models.Listen{{
				ID:    5,
				Time:  ts,
				Track: models.SimpleTrack{ID: 3, Title: "Track"},
			}},
			TotalCount:   1,
			ItemsPerPage: 100,
			CurrentPage:  1,
		},
		topArtists: &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
			Items:        []db.RankedItem[*models.Artist]{{Rank: 1, Item: &models.Artist{ID: 1, Name: "Artist"}}},
			TotalCount:   1,
			ItemsPerPage: 100,
			CurrentPage:  1,
		},
	}
	svc := newTestAnalyticsService(repo, nil, nil)
	r := chi.NewRouter()
	r.Get("/artist/{id}", handlers.GetArtistHandler(svc))
	r.Get("/artist/{id}/aliases", handlers.GetArtistAliasesHandler(svc))
	r.Get("/album/{id}", handlers.GetAlbumHandler(svc))
	r.Get("/track/{id}", handlers.GetTrackHandler(svc))
	r.Get("/listens", handlers.GetListensHandler(svc))
	r.Get("/top/artists", handlers.GetTopArtistsHandler(svc))
	r.Get("/search", handlers.SearchHandler(svc))

	zeroImages := `"image":{"xs":"","small":"","medium":"","large":"","xl":""}`
	tests := []struct {
		name   string
		target string
		want   string
	}{
		{
			name:   "artist",
			target: "/artist/1",
			want: `{"id":1,"musicbrainz_id":null,"name":"Artist","aliases":[],` +
				zeroImages + `,"listen_count":0,"time_listened":0,"first_listen":0,"all_time_rank":0}`,
		},
		{name: "empty artist aliases normalize to array", target: "/artist/1/aliases", want: `[]`},
		{
			name:   "album",
			target: "/album/1",
			want: `{"id":2,"musicbrainz_id":null,"title":"Album",` + zeroImages +
				`,"artists":[],"is_various_artists":false,"listen_count":0,"time_listened":0,"first_listen":0,"all_time_rank":0}`,
		},
		{
			name:   "track",
			target: "/track/1",
			want: `{"id":3,"title":"Track","artists":[],"musicbrainz_id":null,"listen_count":0,"duration":0,` +
				zeroImages + `,"album_id":0,"time_listened":0,"first_listen":0,"all_time_rank":0}`,
		},
		{
			name:   "listens",
			target: "/listens",
			want: `{"items":[{"id":5,"time":"2024-05-06T07:08:09Z","track":{"id":3,"title":"Track","artists":[],` +
				zeroImages + `}}],"total_record_count":1,"items_per_page":100,"has_next_page":false,"current_page":1}`,
		},
		{
			name:   "top artists",
			target: "/top/artists",
			want: `{"items":[{"item":{"id":1,"musicbrainz_id":null,"name":"Artist","aliases":[],` +
				zeroImages + `,"listen_count":0,"time_listened":0,"first_listen":0,"all_time_rank":0},"rank":1}],` +
				`"total_record_count":1,"items_per_page":100,"has_next_page":false,"current_page":1}`,
		},
		{name: "empty search collections normalize to arrays", target: "/search?q=none", want: `{"artists":[],"albums":[],"tracks":[]}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.target, nil))
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.JSONEq(t, tc.want, rec.Body.String())
		})
	}
}

func TestAuthHandlersDTOJSONContract(t *testing.T) {
	t.Run("me returns user DTO without password", func(t *testing.T) {
		user := &models.User{
			ID:       7,
			Username: "alice",
			Role:     models.UserRoleAdmin,
			Password: []byte("secret-hash"),
		}
		req := httptest.NewRequest(http.MethodGet, "/user", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		rec := httptest.NewRecorder()
		handlers.MeHandler().ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"id":7,"username":"alice","role":"admin"}`, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "secret-hash")

		var got dto.User
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, dto.MapUser(user), got)
	})

	t.Run("api keys return metadata DTO and created key once", func(t *testing.T) {
		store := newAPIKeyTestStore(t)
		user := newAPIKeyTestUser(t, store, "alice")
		r := newAPIKeyTestRouter(store)

		rec := apiKeyRequest(r, user.ID, http.MethodPost, "/user/apikeys", `{"label":"laptop"}`)
		require.Equal(t, http.StatusCreated, rec.Code)
		var created dto.CreatedApiKey
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		assert.Positive(t, created.ID)
		assert.Len(t, created.Key, 48)
		assert.Equal(t, "laptop", created.Label)
		assert.Equal(t, user.ID, created.UserID)
		assert.False(t, created.CreatedAt.IsZero())

		rec = apiKeyRequest(r, user.ID, http.MethodGet, "/user/apikeys", "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `"key"`)
		var listed []dto.ApiKey
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
		require.Len(t, listed, 1)
		assert.Equal(t, created.ID, listed[0].ID)
		assert.Equal(t, created.Label, listed[0].Label)
		assert.Equal(t, created.UserID, listed[0].UserID)
	})
}
