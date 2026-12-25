package application_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
)

func getArtistResolutionCandidates(t *testing.T, store *sqlite.Sqlite, artistID int32) ([]models.ArtistResolutionCandidate, *time.Time) {
	t.Helper()
	candidates, fetchedAt, err := store.GetArtistResolutionCandidates(context.Background(), artistID)
	require.NoError(t, err)
	return candidates, fetchedAt
}

func seedStaleResolutionCandidates(t *testing.T, store *sqlite.Sqlite, artistID int32) ([]models.ArtistResolutionCandidate, time.Time) {
	t.Helper()
	fetchedAt := time.Unix(1000, 0).UTC()
	candidates := []models.ArtistResolutionCandidate{
		{
			MbzID:   uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
			Name:    "Stale Candidate",
			Aliases: []string{},
		},
	}
	require.NoError(t, store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
		ID: artistID,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: candidates,
			FetchedAt:  fetchedAt,
		},
	}))
	return candidates, fetchedAt
}

func insertAmbiguousCandidateArtist(t *testing.T, store *sqlite.Sqlite, id int32, name string) {
	t.Helper()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status, resolution_reason) VALUES (?, 'FR', 'Search', 'needs_review', 'ambiguous')`,
		id,
	))
	require.NoError(t, store.Exec(
		`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (?, ?, 'Testing', true)`,
		id, name,
	))
}

type transientSearchCaller struct {
	*mbz.MbzMockCaller
	entered chan int
	calls   int
	err     error
}

func (c *transientSearchCaller) SearchArtists(context.Context, string) ([]*mbz.MusicBrainzArtist, error) {
	c.calls++
	select {
	case c.entered <- c.calls:
	default:
	}
	return nil, c.err
}

type blockingSearchCaller struct {
	*mbz.MbzMockCaller
	entered   chan struct{}
	release   chan struct{}
	calls     atomic.Int32
	active    atomic.Int32
	maxActive atomic.Int32
}

func (c *blockingSearchCaller) SearchArtists(ctx context.Context, name string) ([]*mbz.MusicBrainzArtist, error) {
	current := c.active.Add(1)
	defer c.active.Add(-1)
	for {
		max := c.maxActive.Load()
		if current <= max || c.maxActive.CompareAndSwap(max, current) {
			break
		}
	}
	c.calls.Add(1)
	select {
	case c.entered <- struct{}{}:
	default:
	}
	select {
	case <-c.release:
		return c.MbzMockCaller.SearchArtists(ctx, name)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestBackfillArtistResolution_AmbiguousSavesCandidatesFromSearch(t *testing.T) {
	store := newTestDB()
	require.NoError(t, store.Exec(`INSERT INTO artists (id, resolution_status) VALUES (1, 'pending')`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Legacy Artist', 'Testing', true)`))

	idOne := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idTwo := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	idThree := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	caller := &countingSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"Legacy Artist": {
					{
						ID:             idOne.String(),
						Name:           "Legacy Artist",
						Disambiguation: "first",
						Country:        "ru",
						Area:           mbz.MusicBrainzArea{Name: "Russia"},
						Type:           "Group",
						LifeSpan:       mbz.MusicBrainzLifeSpan{Begin: "2006", End: "2010", Ended: true},
						Score:          100,
						Aliases: []mbz.MusicBrainzArtistAlias{
							{Name: "Alias One"},
							{Name: "Alias One"},
							{Name: "Алиас"},
							{Name: ""},
						},
					},
					{
						ID:             idTwo.String(),
						Name:           "legacy artist",
						Disambiguation: "second",
						Country:        "US",
					},
					{
						ID:      idThree.String(),
						Name:    "Legacy Artist Tribute",
						Country: "GB",
					},
				},
			},
		},
		searches: map[string]int{},
	}

	svc := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState())
	require.NoError(t, svc.BackfillArtistResolution(context.Background()))
	assert.Equal(t, 1, caller.searches["Legacy Artist"])

	row := artistResolutionByName(t, store, "Legacy Artist")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	assert.False(t, row.MbzID.Valid)

	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, []models.ArtistResolutionCandidate{
		{
			MbzID:          idOne,
			Name:           "Legacy Artist",
			Disambiguation: "first",
			Country:        "RU",
			Area:           "Russia",
			Type:           "Group",
			BeginDate:      "2006",
			EndDate:        "2010",
			Ended:          true,
			Score:          100,
			Aliases:        []string{"Alias One", "Алиас"},
			Position:       0,
		},
		{
			MbzID:          idTwo,
			Name:           "legacy artist",
			Disambiguation: "second",
			Country:        "US",
			Aliases:        []string{},
			Position:       1,
		},
	}, candidates)
}

func TestBackfillArtistResolution_ClearsCandidatesOnOutcome(t *testing.T) {
	idOne := "11111111-1111-1111-1111-111111111111"
	tests := []struct {
		name         string
		artistMBZID  string
		searchResult []*mbz.MusicBrainzArtist
		getArtist    *mbz.MusicBrainzArtist
		wantStatus   string
		wantReason   string
	}{
		{
			name:         "search resolved",
			searchResult: []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Artist", Country: "US"}},
			wantStatus:   "resolved",
		},
		{
			name:         "search no country",
			searchResult: []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Artist"}},
			wantStatus:   "needs_review",
			wantReason:   "no_country",
		},
		{
			name:       "search not found",
			wantStatus: "needs_review",
			wantReason: "not_found",
		},
		{
			name:        "mbid resolved",
			artistMBZID: idOne,
			getArtist:   &mbz.MusicBrainzArtist{ID: idOne, Name: "Artist", Country: "US"},
			wantStatus:  "resolved",
		},
		{
			name:        "mbid no country",
			artistMBZID: idOne,
			getArtist:   &mbz.MusicBrainzArtist{ID: idOne, Name: "Artist"},
			wantStatus:  "needs_review",
			wantReason:  "no_country",
		},
		{
			name:        "mbid not found",
			artistMBZID: idOne,
			wantStatus:  "needs_review",
			wantReason:  "not_found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestDB()
			if tt.artistMBZID == "" {
				require.NoError(t, store.Exec(`INSERT INTO artists (id, resolution_status) VALUES (1, 'pending')`))
			} else {
				require.NoError(t, store.Exec(
					`INSERT INTO artists (id, musicbrainz_id, resolution_status) VALUES (1, ?, 'pending')`,
					tt.artistMBZID,
				))
			}
			require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
			seedStaleResolutionCandidates(t, store, 1)

			caller := &mbz.MbzMockCaller{
				ArtistSearches: map[string][]*mbz.MusicBrainzArtist{"Artist": tt.searchResult},
				Artists:        map[uuid.UUID]*mbz.MusicBrainzArtist{},
			}
			if tt.getArtist != nil {
				caller.Artists[uuid.MustParse(tt.artistMBZID)] = tt.getArtist
			}

			svc := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState())
			require.NoError(t, svc.BackfillArtistResolution(context.Background()))

			row := artistResolutionByName(t, store, "Artist")
			assert.Equal(t, tt.wantStatus, row.Status)
			if tt.wantReason == "" {
				assert.False(t, row.Reason.Valid)
			} else {
				assert.Equal(t, tt.wantReason, row.Reason.String)
			}

			candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
			assert.Nil(t, fetchedAt)
			assert.Empty(t, candidates)
		})
	}
}

func TestUpdateArtist_ClearsResolutionCandidates(t *testing.T) {
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tests := []struct {
		name            string
		musicBrainz     ports.MusicBrainzCaller
		cancelLifecycle bool
		wantStatus      string
		wantReason      string
	}{
		{
			name: "resolved",
			musicBrainz: &mbz.MbzMockCaller{
				Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
					mbid: {ID: mbid.String(), Name: "Artist", Country: "US"},
				},
			},
			wantStatus: "resolved",
		},
		{
			name: "no country",
			musicBrainz: &mbz.MbzMockCaller{
				Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
					mbid: {ID: mbid.String(), Name: "Artist"},
				},
			},
			wantStatus: "needs_review",
			wantReason: "no_country",
		},
		{
			name:       "musicbrainz nil",
			wantStatus: "pending",
		},
		{
			name: "transient error",
			musicBrainz: &scriptedArtistCaller{
				MbzMockCaller: &mbz.MbzMockCaller{},
				err:           &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"},
			},
			cancelLifecycle: true,
			wantStatus:      "pending",
		},
		{
			name:        "permanent error",
			musicBrainz: &mbz.MbzErrorCaller{},
			wantStatus:  "needs_review",
			wantReason:  "not_found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := setupUpdateArtistStore(t)
			seedStaleResolutionCandidates(t, store, 1)
			lifecycle := context.Background()
			state := application.NewArtistResolutionBackfillState()
			if tt.cancelLifecycle {
				var cancel context.CancelFunc
				lifecycle, cancel = context.WithCancel(context.Background())
				cancel()
			}
			svc := application.NewCatalogService(application.CatalogDeps{
				Repository:    store,
				MusicBrainz:   tt.musicBrainz,
				Lifecycle:     lifecycle,
				BackfillState: state,
			})

			require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

			row := artistResolutionByName(t, store, "Artist")
			assert.Equal(t, tt.wantStatus, row.Status)
			if tt.wantReason == "" {
				assert.False(t, row.Reason.Valid)
			} else {
				assert.Equal(t, tt.wantReason, row.Reason.String)
			}
			candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
			assert.Nil(t, fetchedAt)
			assert.Empty(t, candidates)
			if tt.cancelLifecycle {
				require.Eventually(t, func() bool {
					return !state.Running()
				}, 2*time.Second, 5*time.Millisecond)
			}
		})
	}
}

func TestBackfillArtistResolution_TransientSearchErrorLeavesSnapshotAndRetries(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Millisecond, 2*time.Millisecond))

	store := newTestDB()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'FR', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist One', 'Testing', true)`))
	oldCandidates, oldFetchedAt := seedStaleResolutionCandidates(t, store, 1)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan int, 4)
	caller := &transientSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       entered,
		err: &ports.MusicBrainzError{
			Transient:  true,
			Status:     "429 Too Many Requests",
			RetryAfter: 30 * time.Millisecond,
		},
	}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		BackfillState: state,
	})
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		done <- svc.BackfillArtistResolution(ctx)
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
		t.Fatal("backfill did not retry search")
	}
	assert.GreaterOrEqual(t, time.Since(start), 25*time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not stop after cancellation")
	}
	assert.False(t, state.Running())

	row := artistResolutionByName(t, store, "Artist One")
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "pending", row.Status)
	assert.False(t, row.Reason.Valid)

	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, oldFetchedAt, *fetchedAt)
	assert.Equal(t, oldCandidates, candidates)
}

func TestBackfillArtistResolutionCandidates_PopulatesLegacyAmbiguous(t *testing.T) {
	store := newTestDB()
	insertAmbiguousCandidateArtist(t, store, 1, "Ambiguous One")
	insertAmbiguousCandidateArtist(t, store, 2, "No Match")
	insertAmbiguousCandidateArtist(t, store, 3, "Already Filled")
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (4, 'FR', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (4, 'Pending Artist', 'Testing', true)`))
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status, resolution_reason) VALUES (5, 'FR', 'Search', 'needs_review', 'not_found')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (5, 'NotFound Artist', 'Testing', true)`))
	insertAmbiguousCandidateArtist(t, store, 6, "Single Match")
	oldCandidates, oldFetchedAt := seedStaleResolutionCandidates(t, store, 3)

	idOne := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idTwo := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	caller := &countingSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"Ambiguous One": {
					{ID: idOne.String(), Name: "Ambiguous One", Country: "US", Score: 100},
					{ID: idTwo.String(), Name: "ambiguous one", Country: "GB", Score: 95},
				},
				"No Match":       {{ID: idOne.String(), Name: "Different Artist", Country: "US"}},
				"Already Filled": {{ID: idOne.String(), Name: "Already Filled", Country: "US"}},
				"Pending Artist": {{ID: idOne.String(), Name: "Pending Artist", Country: "US"}},
				"NotFound Artist": {
					{ID: idOne.String(), Name: "NotFound Artist", Country: "US"},
				},
				"Single Match": {{ID: idOne.String(), Name: "Single Match", Country: "US", Score: 100}},
			},
		},
		searches: map[string]int{},
	}

	svc := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState())
	require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))

	assert.Equal(t, 1, caller.searches["Ambiguous One"])
	assert.Equal(t, 1, caller.searches["No Match"])
	assert.Equal(t, 1, caller.searches["Single Match"])
	assert.Zero(t, caller.searches["Already Filled"])
	assert.Zero(t, caller.searches["Pending Artist"])
	assert.Zero(t, caller.searches["NotFound Artist"])

	row := artistResolutionByName(t, store, "Ambiguous One")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.False(t, row.MbzID.Valid)

	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, []models.ArtistResolutionCandidate{
		{MbzID: idOne, Name: "Ambiguous One", Country: "US", Score: 100, Aliases: []string{}, Position: 0},
		{MbzID: idTwo, Name: "ambiguous one", Country: "GB", Score: 95, Aliases: []string{}, Position: 1},
	}, candidates)

	row = artistResolutionByName(t, store, "No Match")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	candidates, fetchedAt = getArtistResolutionCandidates(t, store, 2)
	require.NotNil(t, fetchedAt)
	assert.Empty(t, candidates)

	candidates, fetchedAt = getArtistResolutionCandidates(t, store, 3)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, oldFetchedAt, *fetchedAt)
	assert.Equal(t, oldCandidates, candidates)

	row = artistResolutionByName(t, store, "Pending Artist")
	assert.Equal(t, "pending", row.Status)
	row = artistResolutionByName(t, store, "NotFound Artist")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "not_found", row.Reason.String)

	row = artistResolutionByName(t, store, "Single Match")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	assert.False(t, row.MbzID.Valid)
	candidates, fetchedAt = getArtistResolutionCandidates(t, store, 6)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, []models.ArtistResolutionCandidate{
		{MbzID: idOne, Name: "Single Match", Country: "US", Score: 100, Aliases: []string{}, Position: 0},
	}, candidates)

	require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))
	assert.Equal(t, 1, caller.searches["Ambiguous One"])
	assert.Equal(t, 1, caller.searches["No Match"])
	assert.Equal(t, 1, caller.searches["Single Match"])
	assert.Zero(t, caller.searches["Already Filled"])
	assert.Zero(t, caller.searches["Pending Artist"])
	assert.Zero(t, caller.searches["NotFound Artist"])
	candidates, fetchedAt = getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Len(t, candidates, 2)
}

func TestBackfillArtistResolutionCandidates_TransientErrorRetriesWithBackoff(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Millisecond, 2*time.Millisecond))

	store := newTestDB()
	insertAmbiguousCandidateArtist(t, store, 1, "Ambiguous Artist")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan int, 4)
	caller := &transientSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		entered:       entered,
		err: &ports.MusicBrainzError{
			Transient:  true,
			Status:     "429 Too Many Requests",
			RetryAfter: 30 * time.Millisecond,
		},
	}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:             store,
		MusicBrainz:            caller,
		CandidateBackfillState: state,
	})
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		done <- svc.BackfillArtistResolutionCandidates(ctx)
	}()

	select {
	case n := <-entered:
		require.Equal(t, 1, n)
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not reach MusicBrainz call")
	}
	select {
	case n := <-entered:
		require.Equal(t, 2, n)
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not retry search")
	}
	assert.GreaterOrEqual(t, time.Since(start), 25*time.Millisecond)
	cancel()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not stop after cancellation")
	}
	assert.False(t, state.Running())
	assert.Equal(t, 2, caller.calls)

	row := artistResolutionByName(t, store, "Ambiguous Artist")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	assert.Nil(t, fetchedAt)
	assert.Empty(t, candidates)
}

func TestBackfillArtistResolutionCandidates_PermanentErrorRecordsEmptySnapshot(t *testing.T) {
	store := newTestDB()
	insertAmbiguousCandidateArtist(t, store, 1, "Ambiguous Artist")
	caller := &scriptedSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		err:           &ports.MusicBrainzError{Status: "403 Forbidden"},
	}
	svc := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState())
	require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))
	assert.Equal(t, 1, caller.calls)

	row := artistResolutionByName(t, store, "Ambiguous Artist")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Empty(t, candidates)

	require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))
	assert.Equal(t, 1, caller.calls)
}

func TestBackfillArtistResolutionCandidates_SingleFlight(t *testing.T) {
	store := newTestDB()
	insertAmbiguousCandidateArtist(t, store, 1, "Ambiguous Artist")
	idOne := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idTwo := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	caller := &blockingSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"Ambiguous Artist": {
					{ID: idOne.String(), Name: "Ambiguous Artist", Country: "US"},
					{ID: idTwo.String(), Name: "ambiguous artist", Country: "GB"},
				},
			},
		},
		entered: make(chan struct{}, 1),
		release: release,
	}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:             store,
		MusicBrainz:            caller,
		CandidateBackfillState: state,
	})
	done := make(chan error, 1)
	go func() {
		done <- svc.BackfillArtistResolutionCandidates(ctx)
	}()

	select {
	case <-caller.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not reach MusicBrainz call")
	}
	assert.True(t, state.Running())

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- svc.BackfillArtistResolutionCandidates(ctx)
	}()
	select {
	case err := <-secondDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("second candidates backfill call did not return")
	}
	assert.Equal(t, int32(1), caller.calls.Load())
	assert.True(t, state.Running())

	unblock()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not finish")
	}
	assert.False(t, state.Running())
	assert.Equal(t, int32(1), caller.calls.Load())
	assert.Equal(t, int32(1), caller.maxActive.Load())

	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Len(t, candidates, 2)
}

func TestBackfillArtistResolutionCandidates_CancelOnSearchStops(t *testing.T) {
	store := newTestDB()
	insertAmbiguousCandidateArtist(t, store, 1, "Ambiguous Artist")
	ctx, cancel := context.WithCancel(context.Background())
	caller := &cancelOnSearchCaller{MbzMockCaller: &mbz.MbzMockCaller{}, cancel: cancel}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:             store,
		MusicBrainz:            caller,
		CandidateBackfillState: state,
	})
	done := make(chan error, 1)
	go func() {
		done <- svc.BackfillArtistResolutionCandidates(ctx)
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("candidates backfill did not stop after cancellation")
	}
	assert.Equal(t, 1, caller.calls)
	assert.False(t, state.Running())

	row := artistResolutionByName(t, store, "Ambiguous Artist")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	assert.Nil(t, fetchedAt)
	assert.Empty(t, candidates)
}

func TestCatalogServiceBackfillArtistResolutionCandidatesUsesPortsAndState(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	repo := newFakeCatalogRepository()
	repo.candidateArtists = []*models.Artist{{ID: 1, Name: "Artist A"}}
	state := application.NewArtistResolutionBackfillState()
	candidateState := application.NewArtistResolutionBackfillState()
	runningDuringCall := false
	mainStateRunning := false
	musicBrainz := &fakeMusicBrainz{
		searchArtistsFn: func(_ context.Context, name string) ([]*ports.MusicBrainzArtist, error) {
			require.Equal(t, "Artist A", name)
			runningDuringCall = candidateState.Running()
			mainStateRunning = state.Running()
			return []*ports.MusicBrainzArtist{
				{
					ID:      id.String(),
					Name:    "Artist A",
					Country: "US",
					Aliases: []ports.MusicBrainzArtistAlias{{Name: "A"}},
				},
			}, nil
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:             repo,
		MusicBrainz:            musicBrainz,
		BackfillState:          state,
		CandidateBackfillState: candidateState,
	})

	require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))
	assert.True(t, runningDuringCall)
	assert.False(t, mainStateRunning)
	assert.False(t, state.Running())
	assert.False(t, candidateState.Running())
	assert.Equal(t, 1, musicBrainz.searchArtistsCalls)
	assert.Equal(t, 2, repo.calls["ArtistsMissingResolutionCandidates"])
	require.Len(t, repo.updateArtists, 1)
	update := repo.updateArtists[0]
	assert.Equal(t, int32(1), update.ID)
	assert.Equal(t, uuid.Nil, update.MusicBrainzID)
	assert.Equal(t, models.ArtistCountry{}, update.Country)
	assert.Equal(t, models.ArtistResolution{}, update.Resolution)
	require.NotNil(t, update.ResolutionCandidates)
	assert.False(t, update.ResolutionCandidates.Clear)
	assert.False(t, update.ResolutionCandidates.FetchedAt.IsZero())
	assert.Equal(t, []models.ArtistResolutionCandidate{
		{
			MbzID:    id,
			Name:     "Artist A",
			Country:  "US",
			Aliases:  []string{"A"},
			Position: 0,
		},
	}, update.ResolutionCandidates.Candidates)
}

func TestCatalogServiceBackfillArtistResolutionCandidatesStateHandling(t *testing.T) {
	t.Run("canceled context is no-op", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		repo := newFakeCatalogRepository()
		musicBrainz := &fakeMusicBrainz{}
		state := application.NewArtistResolutionBackfillState()
		svc := application.NewCatalogService(application.CatalogDeps{
			Repository:             repo,
			MusicBrainz:            musicBrainz,
			CandidateBackfillState: state,
		})
		require.NoError(t, svc.BackfillArtistResolutionCandidates(ctx))
		assert.Zero(t, repo.calls["ArtistsMissingResolutionCandidates"])
		assert.Zero(t, musicBrainz.searchArtistsCalls)
		assert.False(t, state.Running())
	})

	t.Run("repository error resets state", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		wantErr := errors.New("database unavailable")
		repo.errs["ArtistsMissingResolutionCandidates"] = wantErr
		state := application.NewArtistResolutionBackfillState()
		svc := application.NewCatalogService(application.CatalogDeps{
			Repository:             repo,
			MusicBrainz:            &fakeMusicBrainz{},
			CandidateBackfillState: state,
		})
		err := svc.BackfillArtistResolutionCandidates(context.Background())
		require.ErrorIs(t, err, wantErr)
		assert.False(t, state.Running())
	})

	t.Run("missing musicbrainz resets state", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		state := application.NewArtistResolutionBackfillState()
		svc := application.NewCatalogService(application.CatalogDeps{
			Repository:             repo,
			CandidateBackfillState: state,
		})
		err := svc.BackfillArtistResolutionCandidates(context.Background())
		require.ErrorContains(t, err, "musicbrainz caller not configured")
		assert.False(t, state.Running())

		svc.MusicBrainz = &fakeMusicBrainz{}
		require.NoError(t, svc.BackfillArtistResolutionCandidates(context.Background()))
		assert.False(t, state.Running())
		assert.NotZero(t, repo.calls["ArtistsMissingResolutionCandidates"])
	})
}
