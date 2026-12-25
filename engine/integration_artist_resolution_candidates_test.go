package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	migrations_sqlite "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

type integrationResolutionMBZ struct {
	mu             sync.Mutex
	searches       map[string][]*mbz.MusicBrainzArtist
	searchCalls    map[string]int
	searchTotal    int
	artists        map[uuid.UUID]*mbz.MusicBrainzArtist
	getArtistCalls int
	getArtistIDs   []uuid.UUID
}

func newIntegrationResolutionMBZ() *integrationResolutionMBZ {
	return &integrationResolutionMBZ{
		searches:    map[string][]*mbz.MusicBrainzArtist{},
		searchCalls: map[string]int{},
		artists:     map[uuid.UUID]*mbz.MusicBrainzArtist{},
	}
}

func (f *integrationResolutionMBZ) addSearch(name string, artists ...*mbz.MusicBrainzArtist) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches[name] = append(f.searches[name], artists...)
}

func (f *integrationResolutionMBZ) addArtist(artist *mbz.MusicBrainzArtist) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.artists[uuid.MustParse(artist.ID)] = artist
}

func (f *integrationResolutionMBZ) SearchArtists(_ context.Context, name string) ([]*mbz.MusicBrainzArtist, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searchCalls[name]++
	f.searchTotal++
	results := f.searches[name]
	if results == nil {
		return []*mbz.MusicBrainzArtist{}, nil
	}
	return append([]*mbz.MusicBrainzArtist(nil), results...), nil
}

func (f *integrationResolutionMBZ) GetArtist(_ context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getArtistCalls++
	f.getArtistIDs = append(f.getArtistIDs, id)
	artist, ok := f.artists[id]
	if !ok {
		return nil, fmt.Errorf("musicbrainz artist %s: %w", id, ports.ErrMusicBrainzNotFound)
	}
	return artist, nil
}

func (f *integrationResolutionMBZ) GetReleaseTitles(context.Context, uuid.UUID) ([]string, error) {
	return nil, fmt.Errorf("unexpected GetReleaseTitles call")
}

func (f *integrationResolutionMBZ) GetTrack(context.Context, uuid.UUID) (*mbz.MusicBrainzTrack, error) {
	return nil, fmt.Errorf("unexpected GetTrack call")
}

func (f *integrationResolutionMBZ) GetReleaseGroup(context.Context, uuid.UUID) (*mbz.MusicBrainzReleaseGroup, error) {
	return nil, fmt.Errorf("unexpected GetReleaseGroup call")
}

func (f *integrationResolutionMBZ) GetRelease(context.Context, uuid.UUID) (*mbz.MusicBrainzRelease, error) {
	return nil, fmt.Errorf("unexpected GetRelease call")
}

func (f *integrationResolutionMBZ) Shutdown() {}

func (f *integrationResolutionMBZ) searchCount(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.searchCalls[name]
}

func (f *integrationResolutionMBZ) totalSearches() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.searchTotal
}

func (f *integrationResolutionMBZ) getArtistCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.getArtistCalls
}

func (f *integrationResolutionMBZ) getArtistIDList() []uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]uuid.UUID(nil), f.getArtistIDs...)
}

type integrationCandidatesEnv struct {
	t       *testing.T
	store   *sqlite.Sqlite
	app     *application.App
	router  http.Handler
	ctx     context.Context
	session string
	logBuf  bytes.Buffer
	logger  *zerolog.Logger
}

func newIntegrationCandidatesEnv(t *testing.T, mbzc *integrationResolutionMBZ) *integrationCandidatesEnv {
	t.Helper()
	dir := t.TempDir()
	store, err := sqlite.New(dir)
	require.NoError(t, err)

	env := &integrationCandidatesEnv{t: t, store: store}
	l := zerolog.New(&env.logBuf).With().Timestamp().Logger()
	env.logger = &l
	env.ctx = logger.NewContext(&l)
	t.Cleanup(func() { store.Close(context.Background()) })

	cache := memkv.NewStore(10 * time.Minute)
	t.Cleanup(cache.Close)

	app := buildApplication(applicationOptions{
		ctx:           env.ctx,
		store:         store,
		mbzc:          mbzc,
		imageProvider: &images.MockFinder{},
		imageCache:    imagecache.New(t.TempDir()),
		cache:         cache,
	})
	ready := &atomic.Bool{}
	ready.Store(true)
	router := chi.NewRouter()
	bindRoutes(router, ready, app)

	user, err := store.SaveUser(env.ctx, db.SaveUserOpts{
		Username: "integration",
		Password: "password123",
		Role:     models.UserRoleAdmin,
	})
	require.NoError(t, err)
	session, err := store.SaveSession(env.ctx, user.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)

	env.app = app
	env.router = router
	env.session = session.ID.String()
	return env
}

func (e *integrationCandidatesEnv) do(method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "koito_session", Value: e.session})
	req = req.WithContext(logger.NewContext(e.logger))
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func (e *integrationCandidatesEnv) requireNoErrorLogs() {
	e.t.Helper()
	logs := e.logBuf.String()
	require.NotContains(e.t, logs, `"level":"error"`, "unexpected error logs: %s", logs)
}

func newIntegrationMBZArtist(id, name, disambiguation, country, area, artistType, gender, beginDate, endDate string, ended bool, score int, aliases ...string) *mbz.MusicBrainzArtist {
	mbzAliases := make([]mbz.MusicBrainzArtistAlias, 0, len(aliases))
	for _, alias := range aliases {
		mbzAliases = append(mbzAliases, mbz.MusicBrainzArtistAlias{Name: alias})
	}
	artistArea := mbz.MusicBrainzArea{Name: area}
	if country != "" {
		artistArea.Iso3166_1Codes = []string{country}
	}
	return &mbz.MusicBrainzArtist{
		ID:             id,
		Name:           name,
		Disambiguation: disambiguation,
		Country:        country,
		Area:           artistArea,
		Type:           artistType,
		Gender:         gender,
		LifeSpan:       mbz.MusicBrainzLifeSpan{Begin: beginDate, End: endDate, Ended: ended},
		Score:          score,
		Aliases:        mbzAliases,
	}
}

type integrationArtistResolutionRow struct {
	mbzID         sql.NullString
	country       sql.NullString
	countrySource sql.NullString
	status        string
	reason        sql.NullString
	fetchedAt     sql.NullInt64
}

func readIntegrationArtistResolution(t *testing.T, store *sqlite.Sqlite, id int32) integrationArtistResolutionRow {
	t.Helper()
	var row integrationArtistResolutionRow
	require.NoError(t, store.QueryRow(
		`SELECT musicbrainz_id, country, country_source, resolution_status, resolution_reason, resolution_candidates_fetched_at FROM artists WHERE id = ?`,
		id,
	).Scan(&row.mbzID, &row.country, &row.countrySource, &row.status, &row.reason, &row.fetchedAt))
	return row
}

func countIntegrationResolutionCandidates(t *testing.T, store *sqlite.Sqlite, id int32) int {
	t.Helper()
	var count int
	require.NoError(t, store.QueryRow(
		`SELECT COUNT(*) FROM artist_resolution_candidates WHERE artist_id = ?`,
		id,
	).Scan(&count))
	return count
}

func TestIntegrationArtistResolutionCandidatesMigrationFromV6(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "koito.db")
	sqldb, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqldb.Close() })
	sqldb.SetMaxOpenConns(1)
	provider, err := goose.NewProvider(
		goose.DialectSQLite3,
		sqldb,
		migrations_sqlite.Files,
		goose.WithDisableGlobalRegistry(true),
	)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 6)
	require.NoError(t, err)
	_, err = sqldb.Exec(`
		INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status, resolution_reason) VALUES
			(1, '11111111-1111-4111-8111-111111111111', 'US', 'MusicBrainz', 'resolved', NULL),
			(2, NULL, NULL, NULL, 'pending', NULL),
			(3, NULL, 'FR', 'Search', 'needs_review', 'ambiguous'),
			(4, NULL, NULL, NULL, 'needs_review', 'not_found');
		INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES
			(1, 'Existing Resolved', 'Canonical', 1),
			(2, 'Existing Pending', 'Canonical', 1),
			(3, 'Existing Ambiguous', 'Canonical', 1),
			(4, 'Existing NotFound', 'Canonical', 1);
	`)
	require.NoError(t, err)
	require.NoError(t, sqldb.Close())

	store, err := sqlite.New(dir)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	var version int64
	require.NoError(t, store.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&version))
	assert.Equal(t, int64(7), version)

	var tableName string
	require.NoError(t, store.QueryRow(
		`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'artist_resolution_candidates'`,
	).Scan(&tableName))
	assert.Equal(t, "artist_resolution_candidates", tableName)

	resolved := readIntegrationArtistResolution(t, store, 1)
	assert.Equal(t, "11111111-1111-4111-8111-111111111111", resolved.mbzID.String)
	assert.Equal(t, "US", resolved.country.String)
	assert.Equal(t, "MusicBrainz", resolved.countrySource.String)
	assert.Equal(t, "resolved", resolved.status)
	assert.False(t, resolved.reason.Valid)
	assert.False(t, resolved.fetchedAt.Valid)

	pending := readIntegrationArtistResolution(t, store, 2)
	assert.False(t, pending.mbzID.Valid)
	assert.Equal(t, "pending", pending.status)
	assert.False(t, pending.fetchedAt.Valid)

	ambiguous := readIntegrationArtistResolution(t, store, 3)
	assert.Equal(t, "FR", ambiguous.country.String)
	assert.Equal(t, "Search", ambiguous.countrySource.String)
	assert.Equal(t, "needs_review", ambiguous.status)
	assert.Equal(t, "ambiguous", ambiguous.reason.String)
	assert.False(t, ambiguous.fetchedAt.Valid)

	notFound := readIntegrationArtistResolution(t, store, 4)
	assert.Equal(t, "needs_review", notFound.status)
	assert.Equal(t, "not_found", notFound.reason.String)
	assert.False(t, notFound.fetchedAt.Valid)

	for _, id := range []int32{1, 2, 3, 4} {
		assert.Zero(t, countIntegrationResolutionCandidates(t, store, id))
	}

	var aliasCount int
	require.NoError(t, store.QueryRow(`SELECT COUNT(*) FROM artist_aliases`).Scan(&aliasCount))
	assert.Equal(t, 4, aliasCount)

	type aliasRow struct {
		alias   string
		source  string
		primary int
	}
	expectedAliases := map[int32]aliasRow{
		1: {alias: "Existing Resolved", source: "Canonical", primary: 1},
		2: {alias: "Existing Pending", source: "Canonical", primary: 1},
		3: {alias: "Existing Ambiguous", source: "Canonical", primary: 1},
		4: {alias: "Existing NotFound", source: "Canonical", primary: 1},
	}
	for id, expected := range expectedAliases {
		var got aliasRow
		require.NoError(t, store.QueryRow(
			`SELECT alias, source, is_primary FROM artist_aliases WHERE artist_id = ?`, id,
		).Scan(&got.alias, &got.source, &got.primary))
		assert.Equal(t, expected, got, "artist %d alias", id)
	}
}

func TestIntegrationArtistResolutionCandidatesLifecycle(t *testing.T) {
	fake := newIntegrationResolutionMBZ()
	env := newIntegrationCandidatesEnv(t, fake)
	ctx := env.ctx

	ambiguousPending, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Ambiguous Pending"})
	require.NoError(t, err)
	conflictOwnerID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	existingOwner, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{
		Name:          "Existing Conflict Owner",
		MusicBrainzID: conflictOwnerID,
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
	})
	require.NoError(t, err)
	conflictPending, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Conflict Pending"})
	require.NoError(t, err)
	afterConflict, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{Name: "After Conflict"})
	require.NoError(t, err)

	ambiguousReason := models.ArtistResolutionReasonAmbiguous
	legacyAmbiguous, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{
		Name:       "Legacy Ambiguous",
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionNeedsReview, Reason: &ambiguousReason},
	})
	require.NoError(t, err)
	legacyEmpty, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{
		Name:       "Legacy Empty",
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionNeedsReview, Reason: &ambiguousReason},
	})
	require.NoError(t, err)

	matchOneID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	matchTwoID := uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	nonExactID := uuid.MustParse("cccccccc-cccc-4ccc-8ccc-cccccccccccc")
	matchOne := newIntegrationMBZArtist(
		matchOneID.String(), "Ambiguous Pending", "Russian band", "RU", "Russia", "Group", "",
		"2006", "", false, 100, "Ambiguous Pending", "Моторама", "Моторама",
	)
	matchTwo := newIntegrationMBZArtist(
		matchTwoID.String(), "Ambiguous Pending", "French project", "FR", "France", "Person", "Female",
		"2010", "2020", true, 95,
	)
	nonExact := newIntegrationMBZArtist(
		nonExactID.String(), "Ambiguous Pending Tribute", "Not exact", "GB", "United Kingdom", "Group", "",
		"", "", false, 80,
	)
	fake.addSearch("Ambiguous Pending", matchOne, matchTwo, nonExact)
	fake.addArtist(matchOne)
	fake.addArtist(matchTwo)

	conflictMatch := newIntegrationMBZArtist(
		conflictOwnerID.String(), "Conflict Pending", "Conflict match", "US", "United States", "Group", "",
		"", "", false, 100, "Conflict Pending",
	)
	fake.addSearch("Conflict Pending", conflictMatch)

	afterID := uuid.MustParse("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	afterMatch := newIntegrationMBZArtist(
		afterID.String(), "After Conflict", "", "JP", "Japan", "Group", "", "", "", false, 100,
	)
	fake.addSearch("After Conflict", afterMatch)
	fake.addArtist(afterMatch)

	legacyOneID := uuid.MustParse("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee")
	legacyTwoID := uuid.MustParse("ffffffff-ffff-4fff-8fff-ffffffffffff")
	legacyOne := newIntegrationMBZArtist(
		legacyOneID.String(), "Legacy Ambiguous", "German act", "DE", "Germany", "Group", "",
		"1999", "", false, 100,
	)
	legacyTwo := newIntegrationMBZArtist(
		legacyTwoID.String(), "Legacy Ambiguous", "Austrian act", "AT", "Austria", "Group", "",
		"2001", "2010", true, 90,
	)
	fake.addSearch("Legacy Ambiguous", legacyOne, legacyTwo)

	rec := env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", legacyEmpty.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.JSONEq(t, `{"candidates":[],"fetched_at":null}`, rec.Body.String())
	assert.Zero(t, fake.totalSearches())
	assert.Zero(t, fake.getArtistCount())

	require.NoError(t, env.app.Catalog.BackfillArtistResolution(ctx))
	env.requireNoErrorLogs()

	assert.Equal(t, 1, fake.searchCount("Ambiguous Pending"))
	assert.Equal(t, 1, fake.searchCount("Conflict Pending"))
	assert.Equal(t, 1, fake.searchCount("After Conflict"))
	assert.Zero(t, fake.searchCount("Legacy Ambiguous"))
	assert.Zero(t, fake.searchCount("Legacy Empty"))
	assert.Equal(t, 3, fake.totalSearches())
	assert.Zero(t, fake.getArtistCount())

	ambiguousRow := readIntegrationArtistResolution(t, env.store, ambiguousPending.ID)
	assert.False(t, ambiguousRow.mbzID.Valid)
	assert.Equal(t, "needs_review", ambiguousRow.status)
	assert.Equal(t, "ambiguous", ambiguousRow.reason.String)
	assert.True(t, ambiguousRow.fetchedAt.Valid)
	assert.Greater(t, ambiguousRow.fetchedAt.Int64, int64(0))

	candidates, fetchedAt, err := env.store.GetArtistResolutionCandidates(ctx, ambiguousPending.ID)
	require.NoError(t, err)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, ambiguousRow.fetchedAt.Int64, fetchedAt.Unix())
	require.Len(t, candidates, 2)
	assert.Equal(t, matchOneID, candidates[0].MbzID)
	assert.Equal(t, "Ambiguous Pending", candidates[0].Name)
	assert.Equal(t, "Russian band", candidates[0].Disambiguation)
	assert.Equal(t, "RU", candidates[0].Country)
	assert.Equal(t, "Russia", candidates[0].Area)
	assert.Equal(t, "Group", candidates[0].Type)
	assert.Empty(t, candidates[0].Gender)
	assert.Equal(t, "2006", candidates[0].BeginDate)
	assert.Empty(t, candidates[0].EndDate)
	assert.False(t, candidates[0].Ended)
	assert.Equal(t, 100, candidates[0].Score)
	assert.Equal(t, 0, candidates[0].Position)
	assert.Equal(t, []string{"Ambiguous Pending", "Моторама"}, candidates[0].Aliases)

	assert.Equal(t, matchTwoID, candidates[1].MbzID)
	assert.Equal(t, "French project", candidates[1].Disambiguation)
	assert.Equal(t, "FR", candidates[1].Country)
	assert.Equal(t, "France", candidates[1].Area)
	assert.Equal(t, "Person", candidates[1].Type)
	assert.Equal(t, "Female", candidates[1].Gender)
	assert.Equal(t, "2010", candidates[1].BeginDate)
	assert.Equal(t, "2020", candidates[1].EndDate)
	assert.True(t, candidates[1].Ended)
	assert.Equal(t, 95, candidates[1].Score)
	assert.Equal(t, 1, candidates[1].Position)
	assert.Empty(t, candidates[1].Aliases)

	conflictRow := readIntegrationArtistResolution(t, env.store, conflictPending.ID)
	assert.False(t, conflictRow.mbzID.Valid)
	assert.Equal(t, "needs_review", conflictRow.status)
	assert.Equal(t, "ambiguous", conflictRow.reason.String)
	assert.True(t, conflictRow.fetchedAt.Valid)
	conflictCandidates, conflictFetchedAt, err := env.store.GetArtistResolutionCandidates(ctx, conflictPending.ID)
	require.NoError(t, err)
	require.NotNil(t, conflictFetchedAt)
	assert.Equal(t, conflictRow.fetchedAt.Int64, conflictFetchedAt.Unix())
	require.Len(t, conflictCandidates, 1)
	assert.Equal(t, conflictOwnerID, conflictCandidates[0].MbzID)
	assert.Equal(t, "Conflict Pending", conflictCandidates[0].Name)
	assert.Equal(t, "Conflict match", conflictCandidates[0].Disambiguation)
	assert.Equal(t, "US", conflictCandidates[0].Country)

	ownerRow := readIntegrationArtistResolution(t, env.store, existingOwner.ID)
	assert.Equal(t, conflictOwnerID.String(), ownerRow.mbzID.String)
	assert.Equal(t, "resolved", ownerRow.status)
	assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, existingOwner.ID))

	afterRow := readIntegrationArtistResolution(t, env.store, afterConflict.ID)
	assert.Equal(t, afterID.String(), afterRow.mbzID.String)
	assert.Equal(t, "JP", afterRow.country.String)
	assert.Equal(t, "Search", afterRow.countrySource.String)
	assert.Equal(t, "resolved", afterRow.status)
	assert.False(t, afterRow.reason.Valid)
	assert.False(t, afterRow.fetchedAt.Valid)
	assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, afterConflict.ID))

	for _, legacy := range []*models.Artist{legacyAmbiguous, legacyEmpty} {
		row := readIntegrationArtistResolution(t, env.store, legacy.ID)
		assert.Equal(t, "needs_review", row.status)
		assert.Equal(t, "ambiguous", row.reason.String)
		assert.False(t, row.fetchedAt.Valid)
		assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, legacy.ID))
	}

	require.NoError(t, env.app.Catalog.BackfillArtistResolution(ctx))
	assert.Equal(t, 3, fake.totalSearches())
	env.requireNoErrorLogs()

	require.NoError(t, env.app.Catalog.BackfillArtistResolutionCandidates(ctx))
	env.requireNoErrorLogs()

	assert.Equal(t, 1, fake.searchCount("Ambiguous Pending"))
	assert.Equal(t, 1, fake.searchCount("Conflict Pending"))
	assert.Equal(t, 1, fake.searchCount("After Conflict"))
	assert.Equal(t, 1, fake.searchCount("Legacy Ambiguous"))
	assert.Equal(t, 1, fake.searchCount("Legacy Empty"))
	assert.Equal(t, 5, fake.totalSearches())
	assert.Zero(t, fake.getArtistCount())

	legacyAmbiguousRow := readIntegrationArtistResolution(t, env.store, legacyAmbiguous.ID)
	assert.Equal(t, "needs_review", legacyAmbiguousRow.status)
	assert.Equal(t, "ambiguous", legacyAmbiguousRow.reason.String)
	assert.True(t, legacyAmbiguousRow.fetchedAt.Valid)
	legacyCandidates, legacyFetchedAt, err := env.store.GetArtistResolutionCandidates(ctx, legacyAmbiguous.ID)
	require.NoError(t, err)
	require.NotNil(t, legacyFetchedAt)
	assert.Equal(t, legacyAmbiguousRow.fetchedAt.Int64, legacyFetchedAt.Unix())
	require.Len(t, legacyCandidates, 2)
	assert.Equal(t, legacyOneID, legacyCandidates[0].MbzID)
	assert.Equal(t, legacyTwoID, legacyCandidates[1].MbzID)

	legacyEmptyRow := readIntegrationArtistResolution(t, env.store, legacyEmpty.ID)
	assert.Equal(t, "needs_review", legacyEmptyRow.status)
	assert.Equal(t, "ambiguous", legacyEmptyRow.reason.String)
	assert.True(t, legacyEmptyRow.fetchedAt.Valid)
	legacyEmptyCandidates, legacyEmptyFetchedAt, err := env.store.GetArtistResolutionCandidates(ctx, legacyEmpty.ID)
	require.NoError(t, err)
	require.NotNil(t, legacyEmptyFetchedAt)
	assert.Equal(t, legacyEmptyRow.fetchedAt.Int64, legacyEmptyFetchedAt.Unix())
	assert.Empty(t, legacyEmptyCandidates)
	assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, legacyEmpty.ID))

	ambiguousFetchedBefore := readIntegrationArtistResolution(t, env.store, ambiguousPending.ID).fetchedAt.Int64

	require.NoError(t, env.app.Catalog.BackfillArtistResolutionCandidates(ctx))
	env.requireNoErrorLogs()

	assert.Equal(t, 5, fake.totalSearches())
	assert.Equal(t, ambiguousFetchedBefore, readIntegrationArtistResolution(t, env.store, ambiguousPending.ID).fetchedAt.Int64)
	assert.Equal(t, legacyAmbiguousRow.fetchedAt.Int64, readIntegrationArtistResolution(t, env.store, legacyAmbiguous.ID).fetchedAt.Int64)
	assert.Equal(t, legacyEmptyRow.fetchedAt.Int64, readIntegrationArtistResolution(t, env.store, legacyEmpty.ID).fetchedAt.Int64)

	searchesBeforeGet := fake.totalSearches()
	getArtistsBeforeGet := fake.getArtistCount()
	rec = env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", ambiguousPending.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var resp dto.ArtistResolutionCandidatesResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.NotNil(t, resp.FetchedAt)
	assert.Equal(t, ambiguousFetchedBefore, *resp.FetchedAt)
	require.Len(t, resp.Candidates, 2)
	assert.Equal(t, matchOneID, resp.Candidates[0].MbzID)
	assert.Equal(t, "Ambiguous Pending", resp.Candidates[0].Name)
	require.NotNil(t, resp.Candidates[0].Disambiguation)
	assert.Equal(t, "Russian band", *resp.Candidates[0].Disambiguation)
	require.NotNil(t, resp.Candidates[0].Country)
	assert.Equal(t, "RU", *resp.Candidates[0].Country)
	require.NotNil(t, resp.Candidates[0].Area)
	assert.Equal(t, "Russia", *resp.Candidates[0].Area)
	require.NotNil(t, resp.Candidates[0].Type)
	assert.Equal(t, "Group", *resp.Candidates[0].Type)
	assert.Nil(t, resp.Candidates[0].Gender)
	require.NotNil(t, resp.Candidates[0].BeginDate)
	assert.Equal(t, "2006", *resp.Candidates[0].BeginDate)
	assert.Nil(t, resp.Candidates[0].EndDate)
	assert.False(t, resp.Candidates[0].Ended)
	assert.EqualValues(t, 100, resp.Candidates[0].Score)
	assert.Equal(t, []string{"Ambiguous Pending", "Моторама"}, resp.Candidates[0].Aliases)
	assert.Equal(t, matchTwoID, resp.Candidates[1].MbzID)
	require.NotNil(t, resp.Candidates[1].EndDate)
	assert.Equal(t, "2020", *resp.Candidates[1].EndDate)
	assert.True(t, resp.Candidates[1].Ended)

	rec = env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", legacyEmpty.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var emptyRaw struct {
		Candidates json.RawMessage `json:"candidates"`
		FetchedAt  *int64          `json:"fetched_at"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &emptyRaw))
	assert.JSONEq(t, `[]`, string(emptyRaw.Candidates))
	require.NotNil(t, emptyRaw.FetchedAt)
	assert.Equal(t, legacyEmptyRow.fetchedAt.Int64, *emptyRaw.FetchedAt)
	assert.Equal(t, searchesBeforeGet, fake.totalSearches())
	assert.Equal(t, getArtistsBeforeGet, fake.getArtistCount())
	env.requireNoErrorLogs()

	rec = env.do(http.MethodPatch, fmt.Sprintf("/apis/web/v1/artist/%d", ambiguousPending.ID), fmt.Sprintf(`{"mbid":%q}`, matchOneID.String()))
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	env.requireNoErrorLogs()

	assert.Equal(t, 1, fake.getArtistCount())
	assert.Equal(t, []uuid.UUID{matchOneID}, fake.getArtistIDList())
	assert.Equal(t, searchesBeforeGet, fake.totalSearches())

	resolvedRow := readIntegrationArtistResolution(t, env.store, ambiguousPending.ID)
	assert.Equal(t, matchOneID.String(), resolvedRow.mbzID.String)
	assert.Equal(t, "RU", resolvedRow.country.String)
	assert.Equal(t, "MusicBrainz", resolvedRow.countrySource.String)
	assert.Equal(t, "resolved", resolvedRow.status)
	assert.False(t, resolvedRow.reason.Valid)
	assert.False(t, resolvedRow.fetchedAt.Valid)
	assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, ambiguousPending.ID))
	resolvedCandidates, resolvedFetchedAt, err := env.store.GetArtistResolutionCandidates(ctx, ambiguousPending.ID)
	require.NoError(t, err)
	assert.Empty(t, resolvedCandidates)
	assert.Nil(t, resolvedFetchedAt)

	rec = env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", ambiguousPending.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.JSONEq(t, `{"candidates":[],"fetched_at":null}`, rec.Body.String())
	assert.Equal(t, searchesBeforeGet, fake.totalSearches())
	assert.Equal(t, 1, fake.getArtistCount())

	noCountryID := uuid.MustParse("12121212-1212-4121-8121-121212121212")
	noCountryMatch := newIntegrationMBZArtist(
		noCountryID.String(), "Legacy Ambiguous", "No country", "", "", "Group", "", "", "", false, 90,
	)
	fake.addArtist(noCountryMatch)

	rec = env.do(http.MethodPatch, fmt.Sprintf("/apis/web/v1/artist/%d", legacyAmbiguous.ID), fmt.Sprintf(`{"mbid":%q}`, noCountryID.String()))
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	env.requireNoErrorLogs()

	assert.Equal(t, 2, fake.getArtistCount())
	assert.Equal(t, []uuid.UUID{matchOneID, noCountryID}, fake.getArtistIDList())
	assert.Equal(t, searchesBeforeGet, fake.totalSearches())

	noCountryRow := readIntegrationArtistResolution(t, env.store, legacyAmbiguous.ID)
	assert.Equal(t, noCountryID.String(), noCountryRow.mbzID.String)
	assert.False(t, noCountryRow.country.Valid)
	assert.False(t, noCountryRow.countrySource.Valid)
	assert.Equal(t, "needs_review", noCountryRow.status)
	assert.Equal(t, "no_country", noCountryRow.reason.String)
	assert.False(t, noCountryRow.fetchedAt.Valid)
	assert.Zero(t, countIntegrationResolutionCandidates(t, env.store, legacyAmbiguous.ID))

	rec = env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", legacyAmbiguous.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.JSONEq(t, `{"candidates":[],"fetched_at":null}`, rec.Body.String())
	assert.Equal(t, searchesBeforeGet, fake.totalSearches())
	assert.Equal(t, 2, fake.getArtistCount())
	env.requireNoErrorLogs()

	rec = env.do(http.MethodGet, "/apis/web/v1/artist/999999/resolution-candidates", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	rec = env.do(http.MethodPatch, "/apis/web/v1/artist/999999", fmt.Sprintf(`{"mbid":%q}`, matchOneID.String()))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
