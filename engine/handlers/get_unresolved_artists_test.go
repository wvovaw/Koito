package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestGetUnresolvedArtistsHandler(t *testing.T) {
	store := newArtistCountriesTestDB(t)
	base := time.Now().Add(-time.Hour).Unix()

	addCountryArtist(t, store, 1, "Resolved", "GB", base, base+1, base+2, base+3)
	require.NoError(t, store.Exec(`UPDATE artists SET musicbrainz_id = '11111111-1111-1111-1111-111111111111' WHERE id = 1`))
	addCountryArtist(t, store, 2, "Needs Country", nil, base, base+1, base+2)
	require.NoError(t, store.Exec(`UPDATE artists SET musicbrainz_id = '22222222-2222-2222-2222-222222222222', resolution_status = 'needs_review', resolution_reason = 'no_country' WHERE id = 2`))
	addCountryArtist(t, store, 3, "Not Found", nil, base, base+1, base+2, base+3, base+4)
	require.NoError(t, store.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'not_found' WHERE id = 3`))
	addCountryArtist(t, store, 4, "Ambiguous", nil, base, base+1, base+2, base+3, base+4)
	require.NoError(t, store.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'ambiguous' WHERE id = 4`))
	addCountryArtist(t, store, 5, "Legacy", "FR", base, base+1)
	addCountryArtist(t, store, 6, "Various Artists", nil, base, base+1, base+2, base+3, base+4, base+5)

	analytics := newTestAnalyticsService(store, nil, nil)
	r := chi.NewRouter()
	r.Get("/artists/unresolved", handlers.GetUnresolvedArtistsHandler(analytics))
	get := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := get("/artists/unresolved")
	require.Equal(t, http.StatusOK, rec.Code)
	var resp dto.Paginated[dto.Ranked[dto.Artist]]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int32(100), resp.ItemsPerPage)
	require.Equal(t, int64(4), resp.TotalCount)
	require.Len(t, resp.Items, 4)
	require.Equal(t, "Not Found", resp.Items[0].Item.Name)
	require.Equal(t, int64(5), resp.Items[0].Item.ListenCount)
	require.Equal(t, "needs_review", string(resp.Items[0].Item.ResolutionStatus))
	require.NotNil(t, resp.Items[0].Item.ResolutionReason)
	require.Equal(t, "not_found", string(*resp.Items[0].Item.ResolutionReason))
	require.Equal(t, "Ambiguous", resp.Items[1].Item.Name)
	require.Equal(t, "Needs Country", resp.Items[2].Item.Name)
	require.Equal(t, "no_country", string(*resp.Items[2].Item.ResolutionReason))
	require.Equal(t, "Legacy", resp.Items[3].Item.Name)
	require.Equal(t, "FR", resp.Items[3].Item.Country)
	require.Nil(t, resp.Items[3].Item.MbzID)
	require.NotNil(t, resp.Items[0].Item.Aliases)

	rec = get("/artists/unresolved?reason=ambiguous")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int64(1), resp.TotalCount)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Ambiguous", resp.Items[0].Item.Name)

	rec = get("/artists/unresolved?q=needs")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int64(1), resp.TotalCount)
	require.Equal(t, "Needs Country", resp.Items[0].Item.Name)

	rec = get("/artists/unresolved?limit=2&page=2")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int32(2), resp.ItemsPerPage)
	require.Equal(t, int32(2), resp.CurrentPage)
	require.False(t, resp.HasNextPage)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Needs Country", resp.Items[0].Item.Name)
	require.Equal(t, "Legacy", resp.Items[1].Item.Name)

	rec = get("/artists/unresolved?reason=bogus")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid reason", responseError(t, rec))

	rec = get("/artists/unresolved?limit=501")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid limit parameter", responseError(t, rec))
}
