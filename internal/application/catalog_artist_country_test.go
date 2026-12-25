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
	"github.com/gabehf/koito/internal/db"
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

func TestSubmitListen_AliasResolutionPreservesCountry(t *testing.T) {
	store := newTestDB()
	setupTestDataSansMbzIDs(store, t)
	require.NoError(t, store.Exec(`UPDATE artists SET country = 'FR', country_source = 'Search' WHERE id = 1`))
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	mbzc := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			id: {ID: id.String(), Name: "ATARASHII GAKKO!"},
		},
	}
	lifecycle, cancel := context.WithCancel(context.Background())
	cancel()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: mbzc,
		Lifecycle:   lifecycle,
	})
	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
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
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "no_country", row.Reason.String)
	assert.Equal(t, id.String(), row.MbzID.String)
}

func TestSubmitListen_TriggersBackfillForNewArtistWithoutMBID(t *testing.T) {
	store := newTestDB()
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &mbz.MbzMockCaller{
		ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
			"New Artist": {{ID: mbid.String(), Name: "New Artist", Country: "US"}},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		Lifecycle:     ctx,
		BackfillState: state,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"New Artist"},
		Artist:       "New Artist",
		TrackTitle:   "Song",
		ReleaseTitle: "Album",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		row := artistResolutionByName(t, store, "New Artist")
		return row.Status == "resolved" &&
			row.Country.String == "US" &&
			row.CountrySource.String == "Search" &&
			row.MbzID.String == mbid.String()
	}, 2*time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool {
		return !state.Running()
	}, 2*time.Second, 5*time.Millisecond)
}

func TestSubmitListen_DoesNotTriggerBackfillForResolvedArtist(t *testing.T) {
	base := newTestDB()
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	require.NoError(t, base.Exec(`INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status) VALUES (1, ?, 'US', 'MusicBrainz', 'resolved')`, mbid.String()))
	require.NoError(t, base.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Known Artist', 'Testing', true)`))

	store := &blockingArtistsPendingResolutionStore{
		Sqlite:  base,
		entered: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	t.Cleanup(func() { close(store.release) })
	caller := &countingSearchCaller{MbzMockCaller: &mbz.MbzMockCaller{}, searches: map[string]int{}}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		BackfillState: state,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"Known Artist"},
		Artist:       "Known Artist",
		TrackTitle:   "Song",
		ReleaseTitle: "Album",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	assert.False(t, state.Running(), "resolved artist must not trigger backfill")
	select {
	case <-store.entered:
		t.Fatal("backfill queried pending artists for a resolved artist")
	default:
	}
	assert.Empty(t, caller.searches)
}

func TestSubmitListen_RollbackDoesNotTriggerBackfill(t *testing.T) {
	base := newTestDB()
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	store := &blockingArtistsPendingResolutionStore{
		Sqlite:        base,
		entered:       make(chan struct{}, 1),
		release:       make(chan struct{}),
		saveListenErr: errors.New("save listen failed"),
	}
	t.Cleanup(func() { close(store.release) })
	caller := &countingSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"New Artist": {{ID: mbid.String(), Name: "New Artist", Country: "US"}},
			},
		},
		searches: map[string]int{},
	}
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		BackfillState: state,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"New Artist"},
		Artist:       "New Artist",
		TrackTitle:   "Song",
		ReleaseTitle: "Album",
		Time:         time.Now(),
		UserID:       1,
	})
	require.ErrorIs(t, err, store.saveListenErr)

	assert.False(t, state.Running(), "failed transaction must not trigger backfill")
	select {
	case <-store.entered:
		t.Fatal("backfill queried pending artists after rollback")
	default:
	}
	assert.Empty(t, caller.searches)
	var count int
	require.NoError(t, base.QueryRow(`SELECT COUNT(*) FROM artists`).Scan(&count))
	assert.Zero(t, count)
}

func TestSubmitListen_TriggersBackfillWhileBackfillActive(t *testing.T) {
	store := newTestDB()
	idA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	idB := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, idA.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	state := application.NewArtistResolutionBackfillState()
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	caller := &blockingBackfillCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"Artist B": {{ID: idB.String(), Name: "Artist B", Country: "GB"}},
			},
		},
		entered: make(chan struct{}, 1),
		release: release,
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		Lifecycle:     ctx,
		BackfillState: state,
	})
	done := make(chan error, 1)
	go func() {
		done <- svc.BackfillArtistResolution(ctx)
	}()

	select {
	case <-caller.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not reach MusicBrainz call")
	}
	assert.True(t, state.Running())

	err := svc.SubmitListen(ctx, application.SubmitListenOpts{
		ArtistNames:  []string{"Artist B"},
		Artist:       "Artist B",
		TrackTitle:   "Song",
		ReleaseTitle: "Album",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)
	assert.True(t, state.Running(), "active backfill must be marked for rerun")

	unblock()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not finish")
	}
	require.Eventually(t, func() bool {
		return !state.Running()
	}, 2*time.Second, 5*time.Millisecond)

	rowA := artistResolutionByName(t, store, "Artist A")
	assert.Equal(t, "US", rowA.Country.String)
	assert.Equal(t, "resolved", rowA.Status)

	rowB := artistResolutionByName(t, store, "Artist B")
	assert.Equal(t, "GB", rowB.Country.String)
	assert.Equal(t, "resolved", rowB.Status)
	assert.Equal(t, idB.String(), rowB.MbzID.String)
}

type blockingArtistsPendingResolutionStore struct {
	*sqlite.Sqlite
	entered       chan struct{}
	release       chan struct{}
	saveListenErr error
}

func (s *blockingArtistsPendingResolutionStore) ArtistsPendingResolution(ctx context.Context, from int32) ([]*models.Artist, error) {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	select {
	case <-s.release:
		return s.Sqlite.ArtistsPendingResolution(ctx, from)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *blockingArtistsPendingResolutionStore) SaveListen(ctx context.Context, opts db.SaveListenOpts) error {
	if s.saveListenErr != nil {
		return s.saveListenErr
	}
	return s.Sqlite.SaveListen(ctx, opts)
}

func TestBackfillArtistResolution(t *testing.T) {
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

	err := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background())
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

func TestBackfillArtistResolution_ConflictMarksAmbiguousAndContinues(t *testing.T) {
	store := newTestDB()
	idA := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	idB := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (1)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Duplicate Name', 'Testing', true)`))
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status) VALUES (2, ?, 'US', 'MusicBrainz', 'resolved')`,
		idA.String(),
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (2, 'Existing Artist', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id) VALUES (3)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (3, 'Later Artist', 'Testing', true)`))

	caller := &countingSearchCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			ArtistSearches: map[string][]*mbz.MusicBrainzArtist{
				"Duplicate Name": {{ID: idA.String(), Name: "Duplicate Name", Country: "US"}},
				"Later Artist":   {{ID: idB.String(), Name: "Later Artist", Country: "DE"}},
			},
		},
		searches: map[string]int{},
	}

	err := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, caller.searches["Duplicate Name"])
	assert.Equal(t, 1, caller.searches["Later Artist"])

	row := artistResolutionByName(t, store, "Duplicate Name")
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "ambiguous", row.Reason.String)
	assert.False(t, row.MbzID.Valid)

	candidates, fetchedAt := getArtistResolutionCandidates(t, store, 1)
	require.NotNil(t, fetchedAt)
	assert.Equal(t, []models.ArtistResolutionCandidate{
		{
			MbzID:    idA,
			Name:     "Duplicate Name",
			Country:  "US",
			Aliases:  []string{},
			Position: 0,
		},
	}, candidates)

	row = artistResolutionByName(t, store, "Later Artist")
	assert.Equal(t, "DE", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
	assert.Equal(t, idB.String(), row.MbzID.String)
	candidates, fetchedAt = getArtistResolutionCandidates(t, store, 3)
	assert.Nil(t, fetchedAt)
	assert.Empty(t, candidates)
}

func TestBackfillArtistResolution_CanceledContext(t *testing.T) {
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

	err := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(ctx)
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
		return nil, &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"}
	}
	return c.MbzMockCaller.GetArtist(ctx, id)
}

func TestBackfillArtistResolution_RetriesAndContinues(t *testing.T) {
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

	err := newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background())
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

func TestBackfillArtistResolution_TransientErrorStaysPendingAndRespectsRetryAfter(t *testing.T) {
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
		err: &ports.MusicBrainzError{
			Transient:  true,
			Status:     "429 Too Many Requests",
			RetryAfter: 30 * time.Millisecond,
		},
	}
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(ctx)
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
	return nil, &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"}
}

func TestBackfillArtistResolution_SearchErrorStaysPending(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))

	store := newTestDB()
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, NULL)`))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist One', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	caller := &cancelOnSearchCaller{MbzMockCaller: &mbz.MbzMockCaller{}, cancel: cancel}
	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(ctx)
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

func TestBackfillArtistResolution_NonTransientMBIDErrorsNeedReview(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))
	tests := []struct {
		name string
		err  error
	}{
		{name: "not found", err: &ports.MusicBrainzError{NotFound: true, Status: "404 Not Found"}},
		{name: "bad request", err: &ports.MusicBrainzError{NotFound: true, Status: "400 Bad Request"}},
		{name: "forbidden", err: &ports.MusicBrainzError{Status: "403 Forbidden"}},
		{name: "unclassified", err: errors.New("musicbrainz disabled")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestDB()
			id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
			require.NoError(t, store.Exec(
				`INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status) VALUES (1, ?, 'GB', 'Search', 'pending')`,
				id.String(),
			))
			require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

			caller := &scriptedArtistCaller{
				MbzMockCaller: &mbz.MbzMockCaller{},
				err:           tt.err,
			}

			require.NoError(t, newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background()))
			assert.Equal(t, 1, caller.calls)

			row := artistResolutionByName(t, store, "Artist A")
			assert.Equal(t, "GB", row.Country.String)
			assert.Equal(t, "Search", row.CountrySource.String)
			assert.Equal(t, "needs_review", row.Status)
			assert.Equal(t, "not_found", row.Reason.String)
			assert.Equal(t, id.String(), row.MbzID.String)
		})
	}
}

type scriptedSearchCaller struct {
	*mbz.MbzMockCaller
	err   error
	calls int
}

func (c *scriptedSearchCaller) SearchArtists(ctx context.Context, name string) ([]*mbz.MusicBrainzArtist, error) {
	c.calls++
	if c.err != nil {
		return nil, c.err
	}
	return c.MbzMockCaller.SearchArtists(ctx, name)
}

func TestBackfillArtistResolution_PreservesCountryOnReview(t *testing.T) {
	idOne := "11111111-1111-1111-1111-111111111111"
	idTwo := "22222222-2222-2222-2222-222222222222"
	tests := []struct {
		name         string
		results      []*mbz.MusicBrainzArtist
		err          error
		wantStatus   string
		wantReason   string
		wantCountry  string
		wantSource   string
		wantMbzID    string
		wantSearches int
	}{
		{
			name:         "not found",
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantCountry:  "FR",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name: "ambiguous",
			results: []*mbz.MusicBrainzArtist{
				{ID: idOne, Name: "Legacy Artist", Country: "GB"},
				{ID: idTwo, Name: "legacy artist", Country: "US"},
			},
			wantStatus:   "needs_review",
			wantReason:   "ambiguous",
			wantCountry:  "FR",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:         "non-transient search error",
			err:          &ports.MusicBrainzError{NotFound: true, Status: "400 Bad Request"},
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantCountry:  "FR",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:         "unclassified search error",
			err:          errors.New("musicbrainz disabled"),
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantCountry:  "FR",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:         "match without country",
			results:      []*mbz.MusicBrainzArtist{{ID: idOne, Name: "Legacy Artist"}},
			wantStatus:   "needs_review",
			wantReason:   "no_country",
			wantCountry:  "FR",
			wantSource:   "Search",
			wantMbzID:    idOne,
			wantSearches: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestDB()
			require.NoError(t, store.Exec(
				`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'FR', 'Search', 'pending')`,
			))
			require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Legacy Artist', 'Testing', true)`))
			caller := &scriptedSearchCaller{
				MbzMockCaller: &mbz.MbzMockCaller{
					ArtistSearches: map[string][]*mbz.MusicBrainzArtist{"Legacy Artist": tt.results},
				},
				err: tt.err,
			}

			require.NoError(t, newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background()))
			assert.Equal(t, tt.wantSearches, caller.calls)

			row := artistResolutionByName(t, store, "Legacy Artist")
			assert.Equal(t, tt.wantCountry, row.Country.String)
			assert.Equal(t, tt.wantSource, row.CountrySource.String)
			assert.Equal(t, tt.wantStatus, row.Status)
			assert.Equal(t, tt.wantReason, row.Reason.String)
			if tt.wantMbzID == "" {
				assert.False(t, row.MbzID.Valid)
			} else {
				assert.Equal(t, tt.wantMbzID, row.MbzID.String)
			}
		})
	}
}

func TestBackfillArtistResolution_SearchByName(t *testing.T) {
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
			name:         "invalid uuid result",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{ID: "not-a-uuid", Name: "Artist One", Country: "GB"}},
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantSearches: 1,
		},
		{
			name:         "zero uuid result",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{ID: uuid.Nil.String(), Name: "Artist One", Country: "GB"}},
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantSearches: 1,
		},
		{
			name:    "duplicate invalid uuid results",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{ID: "not-a-uuid", Name: "Artist One", Country: "US"},
				{ID: "not-a-uuid", Name: "Artist One", Country: "GB"},
			},
			wantStatus:   "needs_review",
			wantReason:   "not_found",
			wantSearches: 1,
		},
		{
			name:    "valid and invalid uuid results",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{ID: idOne, Name: "Artist One", Country: "GB"},
				{ID: "not-a-uuid", Name: "Artist One", Country: "US"},
			},
			wantCountry:  "GB",
			wantSource:   "Search",
			wantStatus:   "resolved",
			wantMbzID:    idOne,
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

			require.NoError(t, newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(context.Background()))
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

func TestBackfillArtistResolution_CancelStopsRetryPause(t *testing.T) {
	t.Cleanup(application.SetArtistResolutionRetryForTest(time.Hour, time.Hour))

	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	ctx, cancel := context.WithCancel(context.Background())
	caller := &cancelOnCallCaller{MbzMockCaller: &mbz.MbzMockCaller{}, cancel: cancel}

	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, caller, application.NewArtistResolutionBackfillState()).BackfillArtistResolution(ctx)
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("BackfillArtistResolution did not stop after context cancellation")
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

func TestBackfillArtistResolution_StateActiveAndIsolated(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, id.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist A', 'Testing', true)`))

	state := application.NewArtistResolutionBackfillState()
	otherState := application.NewArtistResolutionBackfillState()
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
		done <- newBackfillCatalogService(store, caller, state).BackfillArtistResolution(ctx)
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

type failingArtistResolutionStore struct {
	ports.CatalogRepository
}

func (failingArtistResolutionStore) ArtistsPendingResolution(context.Context, int32) ([]*models.Artist, error) {
	return nil, errors.New("database unavailable")
}

func TestBackfillArtistResolution_StateResetOnError(t *testing.T) {
	state := application.NewArtistResolutionBackfillState()
	err := newBackfillCatalogService(failingArtistResolutionStore{}, &mbz.MbzErrorCaller{}, state).BackfillArtistResolution(context.Background())
	require.Error(t, err)
	assert.False(t, state.Running())
}

func TestBackfillArtistResolution_DisabledMusicBrainzTerminates(t *testing.T) {
	store := newTestDB()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, musicbrainz_id, country, country_source, resolution_status) VALUES (1, ?, 'GB', 'Search', 'pending')`,
		id.String(),
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'With MBID', 'Testing', true)`))
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (2, 'FR', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (2, 'Without MBID', 'Testing', true)`))
	state := application.NewArtistResolutionBackfillState()
	done := make(chan error, 1)
	go func() {
		done <- newBackfillCatalogService(store, &mbz.MbzErrorCaller{}, state).BackfillArtistResolution(context.Background())
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("backfill did not terminate with disabled MusicBrainz")
	}
	assert.False(t, state.Running())

	for name, country := range map[string]string{"With MBID": "GB", "Without MBID": "FR"} {
		row := artistResolutionByName(t, store, name)
		assert.Equal(t, country, row.Country.String, name)
		assert.Equal(t, "Search", row.CountrySource.String, name)
		assert.Equal(t, "needs_review", row.Status, name)
		assert.Equal(t, "not_found", row.Reason.String, name)
	}
}

func TestSubmitListen_DisabledMusicBrainzBackfillTerminates(t *testing.T) {
	store := newTestDB()
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   &mbz.MbzErrorCaller{},
		BackfillState: state,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		ArtistNames:  []string{"Disabled MBZ Artist"},
		Artist:       "Disabled MBZ Artist",
		TrackTitle:   "Song",
		ReleaseTitle: "Album",
		Time:         time.Now(),
		UserID:       1,
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		row := artistResolutionByName(t, store, "Disabled MBZ Artist")
		return row.Status == "needs_review" &&
			row.Reason.String == "not_found" &&
			!state.Running()
	}, 2*time.Second, 5*time.Millisecond)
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

func TestUpdateArtist_TransientErrorPreservesCountry(t *testing.T) {
	store := newTestDB()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'GB', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &scriptedArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{},
		err:           &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   caller,
		Lifecycle:     ctx,
		BackfillState: state,
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "GB", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "pending", row.Status)
	assert.Equal(t, mbid.String(), row.MbzID.String)
	require.Eventually(t, func() bool {
		return !state.Running()
	}, 2*time.Second, 5*time.Millisecond)
}

func TestUpdateArtist_NoCountryPreservesCountry(t *testing.T) {
	store := newTestDB()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'FR', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			mbid: {ID: mbid.String(), Name: "Artist"},
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: caller,
		Lifecycle:   context.Background(),
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "no_country", row.Reason.String)
	assert.Equal(t, mbid.String(), row.MbzID.String)
}

func TestUpdateArtist_ChangesKnownCountry(t *testing.T) {
	store := newTestDB()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'DE', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	caller := &mbz.MbzMockCaller{
		Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
			mbid: {ID: mbid.String(), Name: "Artist", Country: "jp"},
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: caller,
		Lifecycle:   context.Background(),
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "JP", row.Country.String)
	assert.Equal(t, "MusicBrainz", row.CountrySource.String)
	assert.Equal(t, "resolved", row.Status)
	assert.False(t, row.Reason.Valid)
	assert.Equal(t, mbid.String(), row.MbzID.String)
}

func TestUpdateArtist_UnclassifiedErrorMarksReview(t *testing.T) {
	store := newTestDB()
	require.NoError(t, store.Exec(
		`INSERT INTO artists (id, country, country_source, resolution_status) VALUES (1, 'FR', 'Search', 'pending')`,
	))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Artist', 'Testing', true)`))
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: &mbz.MbzErrorCaller{},
		Lifecycle:   context.Background(),
	})

	require.NoError(t, svc.UpdateArtist(context.Background(), 1, mbid))

	row := artistResolutionByName(t, store, "Artist")
	assert.Equal(t, "FR", row.Country.String)
	assert.Equal(t, "Search", row.CountrySource.String)
	assert.Equal(t, "needs_review", row.Status)
	assert.Equal(t, "not_found", row.Reason.String)
	assert.Equal(t, mbid.String(), row.MbzID.String)
}

func TestUpdateArtist_InvalidMBIDNotSaved(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "not found", err: &ports.MusicBrainzError{NotFound: true, Status: "404 Not Found"}},
		{name: "bad request", err: &ports.MusicBrainzError{NotFound: true, Status: "400 Bad Request"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := setupUpdateArtistStore(t)
			mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
			caller := &scriptedArtistCaller{
				MbzMockCaller: &mbz.MbzMockCaller{},
				err:           tc.err,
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
	state := application.NewArtistResolutionBackfillState()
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
		err:           &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	state := application.NewArtistResolutionBackfillState()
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
