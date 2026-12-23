package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func newArtistCountriesTestDB(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	useTestConfig(t)
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	require.NoError(t, store.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', 0x123)`))
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES (1)`))
	return store
}

func addCountryArtist(t *testing.T, store *sqlite.Sqlite, id int32, name string, country any, listenedAt ...int64) {
	t.Helper()
	var source any
	status := "pending"
	if country != nil {
		source = "MusicBrainz"
		status = "resolved"
	}
	require.NoError(t, store.Exec(`INSERT INTO artists(id, country, country_source, resolution_status) VALUES (?,?,?,?)`, id, country, source, status))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (?,?,'Canonical',1)`, id, name))
	require.NoError(t, store.Exec(`INSERT INTO tracks(id, release_id) VALUES (?,1)`, id))
	require.NoError(t, store.Exec(`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (?,?,'Canonical',1)`, id, fmt.Sprintf("Track %d", id)))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (?,?,1)`, id, id))
	for _, ts := range listenedAt {
		require.NoError(t, store.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (?,?,1,'')`, id, ts))
	}
}

func newArtistCountriesRouter(store *sqlite.Sqlite, backfillState *application.ArtistResolutionBackfillState) http.Handler {
	analytics := newTestAnalyticsService(store, nil, backfillState)
	r := chi.NewRouter()
	r.Get("/artist-countries", handlers.GetArtistCountryCountsHandler(analytics))
	r.Get("/artist-countries/{country}/artists", handlers.GetArtistsByCountryHandler(analytics))
	return r
}

func TestGetArtistCountryCountsHandler(t *testing.T) {
	store := newArtistCountriesTestDB(t)
	now := time.Now()
	recent1 := now.Add(-time.Hour).Unix()
	recent2 := now.Add(-2 * time.Hour).Unix()
	recent3 := now.Add(-3 * time.Hour).Unix()
	old := now.AddDate(-1, 0, 0).Unix()

	addCountryArtist(t, store, 1, "Gamma", "GB", recent1, recent2)
	addCountryArtist(t, store, 2, "Delta", "GB", old)
	addCountryArtist(t, store, 3, "Zeta", "FR", recent3)
	addCountryArtist(t, store, 4, "Epsilon", "US", recent3)
	addCountryArtist(t, store, 5, "Eta", nil, recent3)
	addCountryArtist(t, store, 6, "Theta", nil, recent3)
	addCountryArtist(t, store, 7, "No Listens", "GB")

	r := newArtistCountriesRouter(store, application.NewArtistResolutionBackfillState())
	req := httptest.NewRequest(http.MethodGet, "/artist-countries", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp handlers.ArtistCountriesResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	require.Equal(t, int64(2), resp.UnknownArtistCount)
	require.Equal(t, []dto.ArtistCountryCount{
		{Country: "GB", ArtistCount: 2},
		{Country: "FR", ArtistCount: 1},
		{Country: "US", ArtistCount: 1},
	}, resp.Countries)
}

func TestGetArtistCountryCountsHandlerEmpty(t *testing.T) {
	store := newArtistCountriesTestDB(t)

	addCountryArtist(t, store, 1, "Pending", nil)
	require.NoError(t, store.Exec(`UPDATE artists SET musicbrainz_id = ? WHERE id = 1`, "11111111-1111-1111-1111-111111111111"))

	r := newArtistCountriesRouter(store, application.NewArtistResolutionBackfillState())
	req := httptest.NewRequest(http.MethodGet, "/artist-countries", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"countries":[]`)

	var resp handlers.ArtistCountriesResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.NotNil(t, resp.Countries)
	require.Empty(t, resp.Countries)
	require.Zero(t, resp.UnknownArtistCount)
	require.Equal(t, int64(1), resp.PendingArtistCount)
}

func TestGetArtistCountryCountsHandlerPeriodFilter(t *testing.T) {
	store := newArtistCountriesTestDB(t)
	now := time.Now()
	recent := now.Add(-time.Hour).Unix()
	old := now.AddDate(-1, 0, 0).Unix()

	addCountryArtist(t, store, 1, "Recent", "GB", recent)
	addCountryArtist(t, store, 2, "Old FR", "FR", old)
	addCountryArtist(t, store, 3, "Old US", "US", old)

	r := newArtistCountriesRouter(store, application.NewArtistResolutionBackfillState())
	req := httptest.NewRequest(http.MethodGet, "/artist-countries?period=day", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp handlers.ArtistCountriesResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	require.Equal(t, []dto.ArtistCountryCount{
		{Country: "GB", ArtistCount: 1},
	}, resp.Countries)
	require.Zero(t, resp.UnknownArtistCount)

	req = httptest.NewRequest(http.MethodGet, "/artist-countries?period=all_time", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	require.Equal(t, []dto.ArtistCountryCount{
		{Country: "FR", ArtistCount: 1},
		{Country: "GB", ArtistCount: 1},
		{Country: "US", ArtistCount: 1},
	}, resp.Countries)
}

func TestGetArtistsByCountryHandler(t *testing.T) {
	store := newArtistCountriesTestDB(t)
	base := time.Now().Add(-time.Hour).Unix()

	addCountryArtist(t, store, 1, "Alpha", "GB", base, base+1, base+2)
	addCountryArtist(t, store, 2, "Beta", "GB", base, base+1)
	addCountryArtist(t, store, 3, "Alphabet", "GB", base)
	addCountryArtist(t, store, 4, "Alpha US", "US", base, base+1, base+2, base+3, base+4)
	addCountryArtist(t, store, 5, "Gamma", nil, base, base+1, base+2, base+3)

	r := newArtistCountriesRouter(store, application.NewArtistResolutionBackfillState())
	get := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	rec := get("/artist-countries/gb/artists")
	require.Equal(t, http.StatusOK, rec.Code)
	var resp db.PaginatedResponse[db.RankedItem[*models.Artist]]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int32(100), resp.ItemsPerPage)
	require.Equal(t, int64(3), resp.TotalCount)
	require.Len(t, resp.Items, 3)
	require.Equal(t, int32(1), resp.Items[0].Item.ID)
	require.Equal(t, "Alpha", resp.Items[0].Item.Name)
	require.Equal(t, int64(3), resp.Items[0].Item.ListenCount)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, "Beta", resp.Items[1].Item.Name)
	require.Equal(t, int64(2), resp.Items[1].Rank)
	require.Equal(t, "Alphabet", resp.Items[2].Item.Name)
	require.Equal(t, int64(3), resp.Items[2].Rank)

	rec = get("/artist-countries/unknown/artists")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int64(1), resp.TotalCount)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Gamma", resp.Items[0].Item.Name)

	rec = get("/artist-countries/GB/artists?q=ALP")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int64(2), resp.TotalCount)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Alpha", resp.Items[0].Item.Name)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, "Alphabet", resp.Items[1].Item.Name)
	require.Equal(t, int64(3), resp.Items[1].Rank)

	rec = get("/artist-countries/GB/artists?limit=1000")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid limit parameter", responseError(t, rec))

	rec = get("/artist-countries/GB/artists?limit=500")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int32(500), resp.ItemsPerPage)

	rec = get("/artist-countries/GB/artists?limit=1&page=2")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, int32(1), resp.ItemsPerPage)
	require.Equal(t, int32(2), resp.CurrentPage)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Beta", resp.Items[0].Item.Name)
	require.Equal(t, int64(2), resp.Items[0].Rank)

	for _, bad := range []string{"abc", "zz1"} {
		rec = get("/artist-countries/" + bad + "/artists")
		require.Equal(t, http.StatusBadRequest, rec.Code, bad)
		var errResp map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errResp), bad)
		require.Equal(t, "invalid country", errResp["error"], bad)
	}
}

type blockingHandlerArtistCaller struct {
	*mbz.MbzMockCaller
	entered chan struct{}
	release chan struct{}
}

func (c *blockingHandlerArtistCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	select {
	case c.entered <- struct{}{}:
	default:
	}
	select {
	case <-c.release:
		return &mbz.MusicBrainzArtist{Name: "Pending", Country: "GB"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type failingCountryRepo struct {
	ports.StatsRepository
	err error
}

func (r failingCountryRepo) GetArtistCountryCounts(context.Context, db.Timeframe) ([]db.ArtistCountryCount, int64, error) {
	return nil, 0, r.err
}

func (r failingCountryRepo) CountArtistsPendingResolution(context.Context) (int64, error) {
	return 0, r.err
}

func (r failingCountryRepo) GetArtistsByCountryPaginated(context.Context, db.GetArtistsByCountryOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	return nil, r.err
}

func (r failingCountryRepo) GetUnresolvedArtistsPaginated(context.Context, db.GetUnresolvedArtistsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	return nil, r.err
}

func TestArtistCountryHandlersStoreErrors(t *testing.T) {
	repo := failingCountryRepo{err: fmt.Errorf("store down")}
	analytics := newTestAnalyticsService(repo, nil, nil)
	r := chi.NewRouter()
	r.Get("/artist-countries", handlers.GetArtistCountryCountsHandler(analytics))
	r.Get("/artist-countries/{country}/artists", handlers.GetArtistsByCountryHandler(analytics))
	r.Get("/artists/unresolved", handlers.GetUnresolvedArtistsHandler(analytics))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist-countries", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "failed to get artist countries", responseError(t, rec))

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist-countries/GB/artists", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "failed to get artists", responseError(t, rec))

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artists/unresolved", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "failed to get artists", responseError(t, rec))
}

func TestGetArtistCountryCountsHandlerUsesInjectedBackfillState(t *testing.T) {
	store := newArtistCountriesTestDB(t)
	addCountryArtist(t, store, 1, "Pending", nil)
	require.NoError(t, store.Exec(
		`UPDATE artists SET musicbrainz_id = ? WHERE id = 1`,
		"11111111-1111-1111-1111-111111111111",
	))

	state := application.NewArtistResolutionBackfillState()
	otherState := application.NewArtistResolutionBackfillState()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	caller := &blockingHandlerArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       make(chan struct{}, 1),
		release:       release,
	}
	done := make(chan error, 1)
	go func() {
		done <- application.NewCatalogService(application.CatalogDeps{Repository: store, MusicBrainz: caller, BackfillState: state}).BackfillArtistResolution(ctx)
	}()

	select {
	case <-caller.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not start")
	}

	activeRouter := newArtistCountriesRouter(store, state)
	idleRouter := newArtistCountriesRouter(store, otherState)

	counts := func(r http.Handler) handlers.ArtistCountriesResponse {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/artist-countries", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var resp handlers.ArtistCountriesResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
		return resp
	}

	require.True(t, counts(activeRouter).BackfillActive)
	require.False(t, counts(idleRouter).BackfillActive)

	unblock()
	require.NoError(t, <-done)
	require.False(t, state.Running())
	require.False(t, counts(activeRouter).BackfillActive)
}
