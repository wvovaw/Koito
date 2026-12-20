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

type failingArtistCaller struct {
	*mbz.MbzMockCaller
	failID uuid.UUID
	calls  map[uuid.UUID]int
}

func (c *failingArtistCaller) GetArtist(ctx context.Context, id uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls[id]++
	if id == c.failID {
		return nil, errors.New("musicbrainz unavailable")
	}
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

func artistCountryByName(t *testing.T, store interface {
	QueryRow(query string, args ...any) *sql.Row
}, name string) (sql.NullString, sql.NullString) {
	t.Helper()
	var country, source sql.NullString
	require.NoError(t, store.QueryRow(`
		SELECT a.country, a.country_source
		FROM artists a
		JOIN artists_with_name awn ON awn.id = a.id
		WHERE awn.name = ?`, name).Scan(&country, &source))
	return country, source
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

	country, source := artistCountryByName(t, store, "ATARASHII GAKKO!")
	assert.Equal(t, "JP", country.String)
	assert.True(t, source.Valid)
	assert.Equal(t, "MusicBrainz", source.String)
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

	country, source := artistCountryByName(t, store, "ATARASHII GAKKO!")
	assert.False(t, country.Valid, "missing MusicBrainz country must be stored as NULL")
	assert.True(t, source.Valid)
	assert.Equal(t, "MusicBrainz", source.String)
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

	country, source := artistCountryByName(t, store, "ATARASHII GAKKO!")
	assert.Equal(t, "GB", country.String)
	assert.Equal(t, "MusicBrainz", source.String)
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
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id, country, country_source) VALUES (3, ?, 'GB', 'MusicBrainz')`, idC.String()))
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

	country, source := artistCountryByName(t, store, "Artist A")
	assert.Equal(t, "US", country.String)
	assert.Equal(t, "MusicBrainz", source.String)

	country, source = artistCountryByName(t, store, "Artist B")
	assert.False(t, country.Valid)
	assert.True(t, source.Valid)
	assert.Equal(t, "MusicBrainz", source.String)

	country, source = artistCountryByName(t, store, "Artist C")
	assert.Equal(t, "GB", country.String)
	assert.Equal(t, "MusicBrainz", source.String)

	country, source = artistCountryByName(t, store, "Artist D")
	assert.False(t, country.Valid)
	assert.False(t, source.Valid)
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

	country, source := artistCountryByName(t, store, "Artist A")
	assert.False(t, country.Valid)
	assert.False(t, source.Valid)
}

func TestBackfillArtistCountries_RetriesAndContinues(t *testing.T) {
	t.Cleanup(application.SetArtistCountryRetryPauseForTest(time.Millisecond))

	store := newTestDB()
	failID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	okID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (1, ?)`, failID.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (1, 'Failing Artist', 'Testing', true)`))
	require.NoError(t, store.Exec(`INSERT INTO artists (id, musicbrainz_id) VALUES (2, ?)`, okID.String()))
	require.NoError(t, store.Exec(`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (2, 'Working Artist', 'Testing', true)`))

	caller := &failingArtistCaller{
		MbzMockCaller: &mbz.MbzMockCaller{
			Artists: map[uuid.UUID]*mbz.MusicBrainzArtist{
				okID: {Name: "Working Artist", Area: mbz.MusicBrainzArea{Iso3166_1Codes: []string{"DE"}}},
			},
		},
		failID: failID,
		calls:  map[uuid.UUID]int{},
	}

	err := newBackfillCatalogService(store, caller, application.NewArtistCountryBackfillState()).BackfillArtistCountries(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 3, caller.calls[failID])
	assert.Equal(t, 1, caller.calls[okID])

	country, source := artistCountryByName(t, store, "Failing Artist")
	assert.False(t, country.Valid)
	assert.False(t, source.Valid)

	country, source = artistCountryByName(t, store, "Working Artist")
	assert.Equal(t, "DE", country.String)
	assert.Equal(t, "MusicBrainz", source.String)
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
	tests := []struct {
		name         string
		listens      int
		results      []*mbz.MusicBrainzArtist
		wantCountry  string
		wantSource   string
		wantSearches int
	}{
		{
			name:    "single exact match",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{Name: "artist one", Country: "gb"},
				{Name: "Artist One Tribute", Country: "US"},
			},
			wantCountry:  "GB",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:         "match without country",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{Name: "Artist One"}},
			wantCountry:  "",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:         "no exact match",
			listens:      5,
			results:      []*mbz.MusicBrainzArtist{{Name: "Different Artist", Country: "GB"}},
			wantCountry:  "",
			wantSource:   "Search",
			wantSearches: 1,
		},
		{
			name:    "ambiguous countries",
			listens: 5,
			results: []*mbz.MusicBrainzArtist{
				{Name: "Artist One", Country: "US"},
				{Name: "artist one", Country: "GB"},
			},
			wantCountry:  "",
			wantSource:   "",
			wantSearches: 1,
		},
		{
			name:         "below threshold",
			listens:      4,
			results:      []*mbz.MusicBrainzArtist{{Name: "Artist One", Country: "GB"}},
			wantCountry:  "",
			wantSource:   "",
			wantSearches: 0,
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

			country, source := artistCountryByName(t, store, "Artist One")
			if tt.wantCountry == "" {
				assert.False(t, country.Valid)
			} else {
				assert.Equal(t, tt.wantCountry, country.String)
			}
			if tt.wantSource == "" {
				assert.False(t, source.Valid)
			} else {
				assert.Equal(t, tt.wantSource, source.String)
			}
		})
	}
}

func TestBackfillArtistCountries_CancelStopsRetryPause(t *testing.T) {
	t.Cleanup(application.SetArtistCountryRetryPauseForTest(time.Hour))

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

	country, source := artistCountryByName(t, store, "Artist A")
	assert.Equal(t, "US", country.String)
	assert.Equal(t, "MusicBrainz", source.String)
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
