package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

type failingResolutionCandidatesRepo struct {
	ports.StatsRepository
	err error
}

func (r *failingResolutionCandidatesRepo) GetArtistResolutionCandidates(context.Context, int32) ([]models.ArtistResolutionCandidate, *time.Time, error) {
	return nil, nil, r.err
}

func TestGetArtistResolutionCandidatesHandler(t *testing.T) {
	newRouter := func(t *testing.T, svcRepo ports.StatsRepository) http.Handler {
		t.Helper()
		r := chi.NewRouter()
		r.Get("/artist/{id}/resolution-candidates", handlers.GetArtistResolutionCandidatesHandler(newTestAnalyticsService(svcRepo, nil, nil)))
		return r
	}
	get := func(r http.Handler, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}

	t.Run("returns candidates and fetched timestamp", func(t *testing.T) {
		store := newArtistCountriesTestDB(t)
		addCountryArtist(t, store, 1, "Motorama", nil)
		fetchedAt := time.Unix(1760000000, 0).UTC()
		firstMBID := uuid.MustParse("c7bee23e-f9bb-4dee-b1e3-5d49f81cde11")
		secondMBID := uuid.MustParse("deb43a74-c080-4181-9e53-6e9315c9721f")
		require.NoError(t, store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
			ID: 1,
			ResolutionCandidates: &db.ResolutionCandidatesUpdate{
				Candidates: []models.ArtistResolutionCandidate{
					{
						MbzID:          firstMBID,
						Name:           "Motorama",
						Disambiguation: "Russian band",
						Country:        "RU",
						Area:           "Russia",
						Type:           "Group",
						BeginDate:      "2006",
						Score:          100,
					},
					{
						MbzID:     secondMBID,
						Name:      "Motorama",
						Ended:     true,
						BeginDate: "2010",
						EndDate:   "2015",
						Gender:    "male",
						Score:     94,
						Aliases:   []string{"Моторама"},
					},
				},
				FetchedAt: fetchedAt,
			},
		}))

		rec := get(newRouter(t, store), "/artist/1/resolution-candidates")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var resp dto.ArtistResolutionCandidatesResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.NotNil(t, resp.FetchedAt)
		assert.Equal(t, int64(1760000000), *resp.FetchedAt)
		require.Len(t, resp.Candidates, 2)

		first := resp.Candidates[0]
		assert.Equal(t, firstMBID, first.MbzID)
		assert.Equal(t, "Motorama", first.Name)
		require.NotNil(t, first.Disambiguation)
		assert.Equal(t, "Russian band", *first.Disambiguation)
		require.NotNil(t, first.Country)
		assert.Equal(t, "RU", *first.Country)
		require.NotNil(t, first.Area)
		assert.Equal(t, "Russia", *first.Area)
		require.NotNil(t, first.Type)
		assert.Equal(t, "Group", *first.Type)
		assert.Nil(t, first.Gender)
		require.NotNil(t, first.BeginDate)
		assert.Equal(t, "2006", *first.BeginDate)
		assert.Nil(t, first.EndDate)
		assert.False(t, first.Ended)
		assert.Equal(t, int32(100), first.Score)
		assert.NotNil(t, first.Aliases)
		assert.Empty(t, first.Aliases)

		second := resp.Candidates[1]
		assert.Equal(t, secondMBID, second.MbzID)
		assert.True(t, second.Ended)
		require.NotNil(t, second.EndDate)
		assert.Equal(t, "2015", *second.EndDate)
		require.NotNil(t, second.Gender)
		assert.Equal(t, "male", *second.Gender)
		assert.Equal(t, []string{"Моторама"}, second.Aliases)

		var raw map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
		rawCandidate := raw["candidates"].([]any)[0].(map[string]any)
		assert.Nil(t, rawCandidate["gender"])
		assert.Nil(t, rawCandidate["end_date"])
	})

	t.Run("returns empty snapshot with null fetched timestamp", func(t *testing.T) {
		store := newArtistCountriesTestDB(t)
		addCountryArtist(t, store, 2, "Ambiguous", nil)
		require.NoError(t, store.Exec(
			`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'ambiguous' WHERE id = 2`,
		))

		rec := get(newRouter(t, store), "/artist/2/resolution-candidates")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"candidates":[],"fetched_at":null}`, rec.Body.String())

		var resp dto.ArtistResolutionCandidatesResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.NotNil(t, resp.Candidates)
		assert.Empty(t, resp.Candidates)
		assert.Nil(t, resp.FetchedAt)
	})

	t.Run("returns 404 for missing artist", func(t *testing.T) {
		store := newArtistCountriesTestDB(t)
		rec := get(newRouter(t, store), "/artist/999/resolution-candidates")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "artist with specified id could not be found", responseError(t, rec))
	})

	t.Run("returns 400 for invalid id", func(t *testing.T) {
		store := newArtistCountriesTestDB(t)
		rec := get(newRouter(t, store), "/artist/abc/resolution-candidates")
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "invalid artist id", responseError(t, rec))
	})

	t.Run("returns 500 for repository error", func(t *testing.T) {
		repo := &failingResolutionCandidatesRepo{err: errors.New("secret store detail")}
		rec := get(newRouter(t, repo), "/artist/1/resolution-candidates")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "failed to retrieve resolution candidates", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "secret store detail")
	})
}
