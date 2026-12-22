package application_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
)

type countingArtistCaller struct {
	*mbz.MbzMockCaller
	calls map[uuid.UUID]int
}

func (c *countingArtistCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls[id]++
	return c.MbzMockCaller.GetArtist(ctx, id)
}

type cancelOnCallCaller struct {
	*mbz.MbzMockCaller
	cancel context.CancelFunc
	calls  int
}

func (c *cancelOnCallCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls++
	c.cancel()
	return nil, errors.New("musicbrainz unavailable")
}

type artistResolutionRow struct {
	Country       sql.NullString
	CountrySource sql.NullString
	Status        string
	Reason        sql.NullString
	MbzID         sql.NullString
}

func artistResolutionByName(t *testing.T, store interface {
	QueryRow(query string, args ...any) *sql.Row
}, name string) artistResolutionRow {
	t.Helper()
	var row artistResolutionRow
	require.NoError(t, store.QueryRow(`
		SELECT a.country, a.country_source, a.resolution_status, a.resolution_reason, a.musicbrainz_id
		FROM artists a
		JOIN artists_with_name awn ON awn.id = a.id
		WHERE awn.name = ?`, name).Scan(
		&row.Country, &row.CountrySource, &row.Status, &row.Reason, &row.MbzID,
	))
	return row
}

func TestSubmitListen_ArtistCountryFromMusicBrainz(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			id: {
				Name: "ATARASHII GAKKO!",
				Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"jp"}},
			},
		},
	}
	err := newTestCatalogService(store, mbzc, nil).SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"ATARASHII GAKKO!"},
		Artist:       "ATARASHII GAKKO!",
		ArtistMbzIDs: []uuid.UUID{id},
		TrackTitle:   "Tokyo Calling",
		ReleaseTitle: "AG! Calling",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	row := artistResolutionByName(t, store, "ATARASHII GAKKO!")
	assert.Equal(t, "JP", row.Country.String)
	assert.True(t, row.CountrySource.Valid)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
}

func TestSubmitListen_ArtistCountryMissingInMusicBrainz(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			id: {Name: "ATARASHII GAKKO!"},
		},
	}
	err := newTestCatalogService(store, mbzc, nil).SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"ATARASHII GAKKO!"},
		Artist:       "ATARASHII GAKKO!",
		ArtistMbzIDs: []uuid.UUID{id},
		TrackTitle:   "Tokyo Calling",
		ReleaseTitle: "AG! Calling",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	row := artistResolutionByName(t, store, "ATARASHII GAKKO!")
	assert.False(t, row.Country.Valid, "missing MusicBrainz country must be stored as NULL")
	assert.False(t, row.CountrySource.Valid, "country source must not be stored without country")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "no_country", row.Reason.String)
}

func TestSubmitListen_ExistingArtistByAliasGetsCountry(t *testing.T) {
	store := newTestDB()
	setupTestDataSansMbzIDs(store, t)
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			id: {
				Name: "ATARASHII GAKKO!",
				Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"GB"}},
			},
		},
	}
	err := newTestCatalogService(store, mbzc, nil).SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"ATARASHII GAKKO!"},
		Artist:       "ATARASHII GAKKO!",
		ArtistMbzIDs: []uuid.UUID{id},
		TrackTitle:   "Tokyo Calling",
		ReleaseTitle: "AG! Calling",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	row := artistResolutionByName(t, store, "ATARASHII GAKKO!")
	assert.Equal(t, "GB", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
	exists, err := store.RowExists(`SELECT EXISTS (SELECT 1 FROM artists WHERE id = 1 AND musicbrainz_id = $1)`, id)
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestBackfillArtistCountries(t *testing.T) {
	store := newTestDB()
	idA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	idB := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	idC := uuid.MustParse("00000000-0000-0000-0000-000000000003")

	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, idA.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (2, ?)`, idB.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (2, 'Artist B', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status) VALUES (3, ?, 'GB', 'MusicBrainz', 'resolved')`, idC.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (3, 'Artist C', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (4, NULL)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (4, 'Artist D', 'Testing', true)`))

	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			idA: {Name: "Artist A", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"US"}}},
			idB: {Name: "Artist B"},
			idC: {Name: "Artist C", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"FR"}}},
		},
	}
	caller := &countingArtistCaller{MbzMockCaller: mbzc, calls: map[uuid.UUID]int{}}

	err := newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, caller.calls[idA])
	assert.Equal(t, 1, caller.calls[idB])
	assert.Equal(t, 0, caller.calls[idC])

	row := artistResolutionByName(t, store, "Artist A")
	assert.Equal(t, "US", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)

	row = artistResolutionByName(t, store, "Artist B")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "no_country", row.Reason.String)
	assert.Equal(t, idB.String(), row.MbzID.String)

	row = artistResolutionByName(t, store, "Artist C")
	assert.Equal(t, "GB", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)

	row = artistResolutionByName(t, store, "Artist D")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "not_found", row.Reason.String)
}

func TestBackfillArtistCountries_CanceledContext(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			id: {Name: "Artist A", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"US"}}},
		},
	}
	caller := &countingArtistCaller{MbzMockCaller: mbzc, calls: map[uuid.UUID]int{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, caller.calls[id])

	row := artistResolutionByName(t, store, "Artist A")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "pending", row.Status)
}

type flakyArtistCaller struct {
	*mbz.MbzMockCaller
	failID            uuid.UUID
	failuresRemaining int
	calls             map[uuid.UUID]int
}

func (c *flakyArtistCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls[id]++
	if id == c.failID && c.failuresRemaining > 0 {
		c.failuresRemaining--
		return nil, &ports.MusicBrainzHTTPError{StatusCode: 503, Status: "503 Service Unavailable"}
	}
	return c.MbzMockCaller.GetArtist(ctx, id)
}

func TestBackfillArtistCountries_RetriesAndContinues(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Millisecond, 4*time.Millisecond))

	store := newTestDB()
	failID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	okID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, failID.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Failing Artist', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (2, ?)`, okID.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (2, 'Working Artist', 'Testing', true)`))

	caller := &flakyArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
				failID: {Name: "Failing Artist", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"US"}}},
				okID:   {Name: "Working Artist", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"DE"}}},
			},
		},
		failID:            failID,
		failuresRemaining: 2,
		calls:             map[uuid.UUID]int{},
	}

	err := newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 3, caller.calls[failID])
	assert.Equal(t, 1, caller.calls[okID])

	row := artistResolutionByName(t, store, "Failing Artist")
	assert.Equal(t, "US", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)

	row = artistResolutionByName(t, store, "Working Artist")
	assert.Equal(t, "DE", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
}

type scriptedArtistCaller struct {
	*mbz.MbzMockCaller
	entered chan int
	calls   int
	err     error
}

func (c *scriptedArtistCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls++
	select {
	case c.entered <- c.calls:
	default:
	}
	return nil, c.err
}

func TestBackfillArtistCountries_TransientErrorStaysPendingAndRespectsRetryAfter(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Millisecond, 2*time.Millisecond))

	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan int, 4)
	caller := &scriptedArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       entered,
		err: &ports.MusicBrainzHTTPError{
			StatusCode: 429,
			Status:     "429 Too Many Requests",
			RetryAfter: 30 * time.Millisecond,
		},
	}
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(ctx)
	}()

	select {
	case n := <-entered:
		require.Equal(t, 1, n)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not reach MusicBrainz call")
	}
	select {
	case n := <-entered:
		require.Equal(t, 2, n)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not retry pending artist")
	}
	assert.GreaterOrEqual(t, time.Since(start), 25*time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not stop after cancellation")
	}

	row := artistResolutionByName(t, store, "Artist A")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "pending", row.Status)
	assert.False(t, row.Reason.Valid)
}

type cancelOnSearchCaller struct {
	*mbz.MbzMockCaller
	cancel context.CancelFunc
	calls  int
}

func (c *cancelOnSearchCaller) SearchArtists(ctx context.Context, name string) ([]*mbz.MusicBrainzArtist, error) {
	c.calls++
	c.cancel()
	return nil, &ports.MusicBrainzHTTPError{StatusCode: 503, Status: "503 Service Unavailable"}
}

func TestBackfillArtistCountries_SearchErrorStaysPending(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))

	store := newTestDB()
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, NULL)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist One', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	caller := &cancelOnSearchCaller{MbzMockCaller: &mbz.MbzMockCaller{}, cancel: cancel}
	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(ctx)
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not stop after cancellation")
	}
	assert.Equal(t, 1, caller.calls)
	row := artistResolutionByName(t, store, "Artist One")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "pending", row.Status)
	assert.False(t, row.Reason.Valid)
}

type countingSearchCaller struct {
	*mbz.MbzMockCaller
	searches map[string]int
}

func (c *countingSearchCaller) SearchArtists(ctx context.Context, name string) ([]*mbz.MusicBrainzArtist, error) {
	c.searches[name]++
	return c.MbzMockCaller.SearchArtists(ctx, name)
}

func insertArtistWithListens(t *testing.T, store interface {
	Exec(query string, args ...any) error
}, name string, listens int) {
	t.Helper()
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, NULL)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, ?, 'Testing', true)`, name))
	require.NoError(t, store.Exec(`INSERT INTO releases (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO tracks (id, release_id) VALUES (1, 1)`))
	require.NoError(t, store.Exec(`INSERT INTO track_aliases (track_id, alias, source, is_primary) VALUES (1, 'Track', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_tracks (artist_id, track_id) VALUES (1, 1)`))
	for i := 0; i < listens; i++ {
		require.NoError(t, store.Exec(`INSERT INTO listens (track_id, listened_at, user_id, client) VALUES (1, ?, 1, '')`, 1000+i))
	}
}

func TestBackfillArtistCountries_SearchByName(t *testing.T) {
	idOne := "11111111-1111-1111-1111-111111111111"
	idTwo := "22222222-2222-2222-2222-222222222222"
	tests := []struct {
		name         string
		listens      int
		results      []*mbz.MusicBrainzArtist
		wantCountry  string
		wantSource   string
		wantStatus   string
		wantReason   string
		wantMbzID    string
		wantSearches int
	}{
		{
			name:    "single exact match",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{ID: idOne, Name: "artist one", Country: "gb"},
				{ID: idTwo, Name: "Artist One Tribute", Country: "US"},
			},
			wantCountry:  "GB",
			wantSource:   "Search",
			wantStatus:   "resolved",
			wantMbzID:    idOne,
			wantSearches: 1,
		},
		{
			name:         "match without country",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Artist One"}},
			wantStatus:   "needs_review",
			wantReason:   "no_country",
			wantMbzID:    idOne,
			wantSearches: 1,
		},
		{
			name:         "no exact match",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Different Artist", Country: "GB"}},
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantSearches: 1,
		},
		{
			name:    "ambiguous exact matches",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{ID: idOne, Name: "Artist One", Country: "US"},
				{ID: idTwo, Name: "artist one", Country: "GB"},
			},
			wantStatus:   "needs_review",
			wantReason:   "ambiguous",
			wantSearches: 1,
		},
		{
			name:    "ambiguous same country",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{ID: idOne, Name: "Artist One", Country: "US"},
				{ID: idTwo, Name: "Artist One", Country: "US"},
			},
			wantStatus:   "needs_review",
			wantReason:   "ambiguous",
			wantSearches: 1,
		},
		{
			name:         "empty results",
			listens:      5,
			results:      nil,
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantSearches: 1,
		},
		{
			name:         "low listen count is still resolved",
			listens:      4,
			results:      []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Artist One", Country: "GB"}},
			wantCountry:  "GB",
			wantSource:   "Search",
			wantStatus:   "resolved",
			wantMbzID:    idOne,
			wantSearches: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestDB()
			insertArtistWithListens(t, store, "Artist One", tt.listens)
			caller := &countingSearchCaller{
				MbzMockCaller: &mbz.MbzMockCaller{
					ArtistSearches: map[string][]*mbz.MusicBrainzArtist{"Artist One": tt.results},
				},
				searches: map[string]int{},
			}

			require.NoError(t, newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(context.Background()))
			assert.Equal(t, tt.wantSearches, caller.searches["Artist One"])

			row := artistResolutionByName(t, store, "Artist One")
			if tt.wantCountry == "" {
				assert.False(t, row.Country.Valid)
			} else {
				assert.Equal(t, tt.wantCountry, row.Country.String)
			}
			if tt.wantSource == "" {
				assert.False(t, row.CountrySource.Valid)
			} else {
				assert.Equal(t, tt.wantSource, row.CountrySource.String)
			}
			assert.Equal(t, tt.wantStatus, row.Status)
			if tt.wantReason == "" {
				assert.False(t, row.Reason.Valid)
			} else {
				assert.Equal(t, tt.wantReason, row.Reason.String)
			}
			if tt.wantMbzID == "" {
				assert.False(t, row.MbzID.Valid)
			} else {
				assert.Equal(t, tt.wantMbzID, row.MbzID.String)
			}
		})
	}
}

func TestBackfillArtistCountries_CancelStopsRetryPause(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))

	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	caller := &cancelOnCallCaller{MbzMockCaller: &mbz.MbzMockCaller{}, cancel: cancel}

	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(ctx)
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("BackfillArtistCountries did not stop after context cancellation")
	}
	assert.Equal(t, 1, caller.calls)
	assert.Equal(t, "pending", artistResolutionByName(t, store, "Artist A").Status)
}

type blockingBackfillCaller struct {
	*mbz.MbzMockCaller
	entered chan struct{}
	release chan struct{}
}

func (c *blockingBackfillCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	select {
	case c.entered <- struct{}{}:
	default:
	}
	select {
	case <-c.release:
		return &mbz.MusicBrainzArtist{Name: "Artist A", Country: "US"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestBackfillArtistCountries_StateActiveAndIsolated(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	state := application.NewArtistCountryBackfillState()
	otherState := application.NewArtistCountryBackfillState()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	caller := &blockingBackfillCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       make(chan struct{}, 1),
		release:       release,
	}
	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, caller, state).BackfillArtistCountries(ctx)
	}()

	select {
	case <-caller.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not reach MusicBrainz call")
	}

	assert.True(t, state.Running())
	assert.False(t, otherState.Running(), "state must not be shared globally")

	unblock()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not finish")
	}
	assert.False(t, state.Running())
	assert.False(t, otherState.Running())

	row := artistResolutionByName(t, store, "Artist A")
	assert.Equal(t, "US", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
}

type failingCountryArtistStore struct {
	ports.CatalogRepository
}

func (failingCountryArtistStore) ArtistsWithoutCountry(context.Context, int32) ([]*models.Artist, error) {
	return nil, errors.New("database unavailable")
}

func TestBackfillArtistCountries_StateResetOnError(t *testing.T) {
	state := application.NewArtistCountryBackfillState()
	err := newBackfillCatalogService(failingCountryArtistStore{}, &mbz.MbzErrorCaller{}, state).BackfillArtistCountries(context.Background())
	require.Error(t, err)
	assert.False(t, state.Running())
}

func setupUpdateArtistStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	store := newTestDB()
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
	return store
}

func TestUpdateArtist_ResolvesCountryFromMusicBrainz(t *testing.T) {
	store := setupUpdateArtistStore(t)
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			mbid: {ID: mbid.String(), Name: "Artist", Country: "jp"},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: caller,
		Lifecycle:   ctx,
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "JP", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
	assert.Equal(t, mbid.String(), row.MbzID.String)
}

func TestUpdateArtist_NoCountryNeedsReview(t *testing.T) {
	store := setupUpdateArtistStore(t)
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			mbid: {ID: mbid.String(), Name: "Artist"},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: caller,
		Lifecycle:   ctx,
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.False(t, row.Country.Valid)
	assert.False(t, row.CountrySource.Valid)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "no_country", row.Reason.String)
	assert.Equal(t, mbid.String(), row.MbzID.String)
}

func TestUpdateArtist_InvalidMBIDNotSaved(t *testing.T) {
	for _, tc := range []struct {
		name       string
		statusCode int
		status     string
	}{
		{name: "not found", statusCode: 404, status: "404 Not Found"},
		{name: "bad request", statusCode: 400, status: "400 Bad Request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := setupUpdateArtistStore(t)
			mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
			caller := &scriptedArtistCaller{
				MbzMockCaller: &mbz.MbzMockCaller{},
				err: &ports.MusicBrainzHTTPError{
					StatusCode: tc.statusCode,
					Status:     tc.status,
				},
			}
			svc := application.NewCatalogService(application.CatalogDeps{
				Repository:  store,
				MusicBrainz: caller,
				Lifecycle:   context.Background(),
			})

			err := svc.UpdateArtist(context.Background(), 1, mbid)
			require.ErrorIs(t, err, application.ErrMusicBrainzArtistNotFound)
			assert.Equal(t, 1, caller.calls)

			row := artistResolutionByName(t, store, "Artist")
			assert.False(t, row.MbzID.Valid)
			assert.False(t, row.Country.Valid)
			assert.Equal(t, "pending", row.Status)
			assert.False(t, row.Reason.Valid)
		})
	}
}

func TestUpdateArtist_TransientErrorStaysPendingThenBackfills(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Millisecond, 5*time.Millisecond))
	store := setupUpdateArtistStore(t)
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &flakyArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
				mbid: {ID: mbid.String(), Name: "Artist", Country: "US"},
			},
		},
		failID:            mbid,
		failuresRemaining: 1,
		calls:             map[uuid.UUID]int{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	state := application.NewArtistCountryBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		Lifecycle:     ctx,
		BackfillState: state,
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, mbid.String(), row.MbzID.String)
	require.Eventually(t, func() bool {
		var status string
		err := store.QueryRow(`SELECT resolution_status FROM artists WHERE id = 1`).Scan(&status)
		return err == nil && status == "resolved"
	}, 2*time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool {
		return !state.Running()
	}, 2*time.Second, 5*time.Millisecond)
	row = artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "US", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
	assert.GreaterOrEqual(t, caller.calls[mbid], 2)
}

func TestUpdateArtist_TransientErrorStopsOnCanceledLifecycle(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))
	store := setupUpdateArtistStore(t)
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	entered := make(chan int, 4)
	caller := &scriptedArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       entered,
		err:           &ports.MusicBrainzHTTPError{StatusCode: 503, Status: "503 Service Unavailable"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	state := application.NewArtistCountryBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		Lifecycle:     ctx,
		BackfillState: state,
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))
	select {
	case n := <-entered:
		require.Equal(t, 1, n)
	case <-time.After(2 * time.Second):
		t.Fatal("update did not call MusicBrainz")
	}
	select {
	case n := <-entered:
		require.Equal(t, 2, n)
	case <-time.After(2 * time.Second):
		t.Fatal("background backfill did not start")
	}

	cancel()
	require.Eventually(t, func() bool {
		return !state.Running()
	}, 2*time.Second, 5*time.Millisecond)

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, mbid.String(), row.MbzID.String)
	assert.Equal(t, "pending", row.Status)
	assert.False(t, row.Country.Valid)
}
