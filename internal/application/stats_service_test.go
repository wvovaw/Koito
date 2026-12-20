package application_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
)

type testCache struct {
	mu          sync.Mutex
	values      map[string]any
	expirations map[string]time.Duration
	deleted     []string
}

func newTestCache() *testCache {
	return &testCache{
		values:      map[string]any{},
		expirations: map[string]time.Duration{},
	}
}

func (c *testCache) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok
}

func (c *testCache) Set(key string, value any, expiration ...time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
	if len(expiration) > 0 {
		c.expirations[key] = expiration[0]
	} else {
		delete(c.expirations, key)
	}
}

func (c *testCache) DeletePrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleted = append(c.deleted, prefix)
	for key := range c.values {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.values, key)
		}
	}
}

type observingCache struct {
	*testCache
	getCalls chan struct{}
}

func newObservingCache(size int) *observingCache {
	return &observingCache{testCache: newTestCache(), getCalls: make(chan struct{}, size)}
}

func (c *observingCache) Get(key string) (any, bool) {
	v, ok := c.testCache.Get(key)
	select {
	case c.getCalls <- struct{}{}:
	default:
	}
	return v, ok
}

type fakeStatsRepository struct {
	ports.StatsRepository

	mu    sync.Mutex
	calls map[string]int

	listenCount int64
	trackCount  int64
	albumCount  int64
	artistCount int64
	timeCount   int64
	activeDays  int
	streak      int

	countListensFn func(context.Context, db.Timeframe) (int64, error)
	err            error
	failOn         string
}

func (r *fakeStatsRepository) record(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls == nil {
		r.calls = map[string]int{}
	}
	r.calls[name]++
}

func (r *fakeStatsRepository) callCount(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls[name]
}

func (r *fakeStatsRepository) errFor(name string) error {
	if r.failOn != "" && r.failOn != name {
		return nil
	}
	return r.err
}

func (r *fakeStatsRepository) CountListens(ctx context.Context, tf db.Timeframe) (int64, error) {
	r.record("CountListens")
	if r.countListensFn != nil {
		return r.countListensFn(ctx, tf)
	}
	return r.listenCount, r.errFor("CountListens")
}

func (r *fakeStatsRepository) CountTracks(context.Context, db.Timeframe) (int64, error) {
	r.record("CountTracks")
	return r.trackCount, r.errFor("CountTracks")
}

func (r *fakeStatsRepository) CountAlbums(context.Context, db.Timeframe) (int64, error) {
	r.record("CountAlbums")
	return r.albumCount, r.errFor("CountAlbums")
}

func (r *fakeStatsRepository) CountArtists(context.Context, db.Timeframe) (int64, error) {
	r.record("CountArtists")
	return r.artistCount, r.errFor("CountArtists")
}

func (r *fakeStatsRepository) CountTimeListened(context.Context, db.Timeframe) (int64, error) {
	r.record("CountTimeListened")
	return r.timeCount, r.errFor("CountTimeListened")
}

func (r *fakeStatsRepository) GetActiveDays(context.Context, *time.Location) (int, error) {
	r.record("GetActiveDays")
	return r.activeDays, r.errFor("GetActiveDays")
}

func (r *fakeStatsRepository) GetLongestListenStreak(context.Context, db.ListenActivityOpts) (int, error) {
	r.record("GetLongestListenStreak")
	return r.streak, r.errFor("GetLongestListenStreak")
}

func utcTimeframe() db.Timeframe {
	return db.Timeframe{Timezone: time.UTC}
}

func TestStatsServiceCacheMissComputesAndCaches(t *testing.T) {
	repo := &fakeStatsRepository{
		listenCount: 10,
		trackCount:  4,
		albumCount:  2,
		artistCount: 2,
		timeCount:   600,
		activeDays:  5,
		streak:      3,
	}
	cache := newTestCache()
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	resp, err := svc.GetStats(context.Background(), "period=all_time", utcTimeframe())
	require.NoError(t, err)

	assert.Equal(t, &application.StatsResponse{
		ListenCount:     10,
		TrackCount:      4,
		AlbumCount:      2,
		ArtistCount:     2,
		MinutesListened: 10,
		DaysActive:      5,
		LongestStreak:   3,
		AvgDailyPlays:   2,
		TracksPerArtist: 2,
		AlbumsPerArtist: 1,
	}, resp)
	for _, name := range []string{"CountListens", "CountTracks", "CountAlbums", "CountArtists", "CountTimeListened", "GetActiveDays", "GetLongestListenStreak"} {
		assert.Equal(t, 1, repo.callCount(name), name)
	}

	key := application.StatsCacheKeyPrefix + "period=all_time_UTC"
	cached, ok := cache.Get(key)
	require.True(t, ok)
	assert.Same(t, resp, cached)
	assert.Equal(t, 30*time.Minute, cache.expirations[key])

	again, err := svc.GetStats(context.Background(), "period=all_time", utcTimeframe())
	require.NoError(t, err)
	assert.Same(t, resp, again)
	assert.Equal(t, 1, repo.callCount("CountListens"), "cache hit must not query the repository")
}

func TestStatsServiceCacheHitSkipsRepository(t *testing.T) {
	repo := &fakeStatsRepository{err: errors.New("must not be called")}
	cache := newTestCache()
	cached := &application.StatsResponse{ListenCount: 7}
	cache.Set(application.StatsCacheKeyPrefix+"q_UTC", cached, time.Minute)
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	resp, err := svc.GetStats(context.Background(), "q", utcTimeframe())
	require.NoError(t, err)
	assert.Same(t, cached, resp)
	assert.Zero(t, repo.callCount("CountListens"))
}

func TestStatsServiceSeparatesKeysByQueryAndTimezone(t *testing.T) {
	repo := &fakeStatsRepository{listenCount: 1, trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1}
	cache := newTestCache()
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	_, err := svc.GetStats(context.Background(), "period=day", utcTimeframe())
	require.NoError(t, err)
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	_, err = svc.GetStats(context.Background(), "period=day", db.Timeframe{Timezone: ny})
	require.NoError(t, err)
	_, err = svc.GetStats(context.Background(), "period=week", utcTimeframe())
	require.NoError(t, err)

	assert.Equal(t, 3, repo.callCount("CountListens"))
	_, ok := cache.Get(application.StatsCacheKeyPrefix + "period=day_UTC")
	assert.True(t, ok)
	_, ok = cache.Get(application.StatsCacheKeyPrefix + "period=day_America/New_York")
	assert.True(t, ok)
	_, ok = cache.Get(application.StatsCacheKeyPrefix + "period=week_UTC")
	assert.True(t, ok)
}

func TestStatsServiceCoalescesConcurrentIdenticalRequests(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var once sync.Once
	repo := &fakeStatsRepository{
		listenCount: 1, trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1,
		countListensFn: func(context.Context, db.Timeframe) (int64, error) {
			once.Do(func() { entered <- struct{}{} })
			<-release
			return 5, nil
		},
	}
	const n = 8
	cache := newObservingCache(n + 2)
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	start := make(chan struct{})
	type result struct {
		resp *application.StatsResponse
		err  error
	}
	results := make(chan result, n)
	for i := 0; i < n; i++ {
		go func() {
			<-start
			resp, err := svc.GetStats(context.Background(), "q", utcTimeframe())
			results <- result{resp: resp, err: err}
		}()
	}
	close(start)
	for i := 0; i < n+1; i++ {
		select {
		case <-cache.getCalls:
		case <-time.After(2 * time.Second):
			t.Fatal("not all requests reached the cache")
		}
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("repository call did not start")
	}
	time.Sleep(20 * time.Millisecond)
	close(release)

	first := <-results
	require.NoError(t, first.err)
	for i := 1; i < n; i++ {
		got := <-results
		require.NoError(t, got.err)
		assert.Same(t, first.resp, got.resp)
	}
	assert.Equal(t, 1, repo.callCount("CountListens"))
	assert.Equal(t, int64(5), first.resp.ListenCount)
}

func TestStatsServiceDoesNotCoalesceDifferentKeys(t *testing.T) {
	var calls int
	var mu sync.Mutex
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	repo := &fakeStatsRepository{
		trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1,
		countListensFn: func(context.Context, db.Timeframe) (int64, error) {
			mu.Lock()
			calls++
			n := calls
			mu.Unlock()
			entered <- struct{}{}
			<-release
			return int64(n), nil
		},
	}
	cache := newObservingCache(8)
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	done := make(chan *application.StatsResponse, 2)
	for _, query := range []string{"q=a", "q=b"} {
		go func(query string) {
			resp, err := svc.GetStats(context.Background(), query, utcTimeframe())
			if err != nil {
				t.Errorf("GetStats(%q): %v", query, err)
				return
			}
			done <- resp
		}(query)
	}
	for i := 0; i < 4; i++ {
		select {
		case <-cache.getCalls:
		case <-time.After(2 * time.Second):
			t.Fatal("both requests should reach the cache")
		}
	}
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("both different keys should call the repository")
		}
	}
	close(release)

	a := <-done
	b := <-done
	assert.NotSame(t, a, b)
	assert.ElementsMatch(t, []int64{1, 2}, []int64{a.ListenCount, b.ListenCount})
}

func TestStatsServiceErrorsAreNotCached(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	repo := &fakeStatsRepository{
		trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1,
		countListensFn: func(context.Context, db.Timeframe) (int64, error) {
			mu.Lock()
			calls++
			n := calls
			mu.Unlock()
			if n == 1 {
				entered <- struct{}{}
				<-release
				return 0, errors.New("db down")
			}
			return 3, nil
		},
	}
	const waiters = 3
	cache := newObservingCache(waiters + 2)
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	start := make(chan struct{})
	errCh := make(chan error, waiters)
	for i := 0; i < waiters; i++ {
		go func() {
			<-start
			_, err := svc.GetStats(context.Background(), "q", utcTimeframe())
			errCh <- err
		}()
	}
	close(start)
	for i := 0; i < waiters+1; i++ {
		select {
		case <-cache.getCalls:
		case <-time.After(2 * time.Second):
			t.Fatal("not all requests reached the cache")
		}
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("repository call did not start")
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	for i := 0; i < waiters; i++ {
		err := <-errCh
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to get listens: db down")
	}
	_, ok := cache.Get(application.StatsCacheKeyPrefix + "q_UTC")
	assert.False(t, ok, "errors must not be cached")
	assert.Equal(t, 1, repo.callCount("CountListens"))

	resp, err := svc.GetStats(context.Background(), "q", utcTimeframe())
	require.NoError(t, err)
	assert.Equal(t, int64(3), resp.ListenCount)
	assert.Equal(t, 2, repo.callCount("CountListens"), "a later retry must recompute")
	_, ok = cache.Get(application.StatsCacheKeyPrefix + "q_UTC")
	assert.True(t, ok)
}

func TestStatsServiceComputeErrors(t *testing.T) {
	sentinel := errors.New("db down")
	tests := []struct {
		method  string
		message string
	}{
		{method: "CountListens", message: "failed to get listens"},
		{method: "CountTracks", message: "failed to get tracks"},
		{method: "CountAlbums", message: "failed to get albums"},
		{method: "CountArtists", message: "failed to get artists"},
		{method: "CountTimeListened", message: "failed to get time listened"},
		{method: "GetActiveDays", message: "failed to get active days"},
		{method: "GetLongestListenStreak", message: "failed to get longest streak"},
	}
	for _, tc := range tests {
		t.Run(tc.method, func(t *testing.T) {
			repo := &fakeStatsRepository{
				listenCount: 1, trackCount: 1, albumCount: 1, artistCount: 1,
				timeCount: 60, activeDays: 1, streak: 1,
				err: sentinel, failOn: tc.method,
			}
			cache := newTestCache()
			svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

			_, err := svc.GetStats(context.Background(), "q", utcTimeframe())
			require.ErrorIs(t, err, sentinel)
			assert.Contains(t, err.Error(), tc.message)
			_, cached := cache.Get(application.StatsCacheKeyPrefix + "q_UTC")
			assert.False(t, cached, "errors must not be cached")
		})
	}

	t.Run("nil cache still computes stats", func(t *testing.T) {
		repo := &fakeStatsRepository{listenCount: 2, trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1}
		svc := application.NewStatsService(application.StatsDeps{Repository: repo})
		resp, err := svc.GetStats(context.Background(), "q", utcTimeframe())
		require.NoError(t, err)
		assert.Equal(t, int64(2), resp.ListenCount)
	})
}

func TestStatsServiceIgnoresWrongCachedType(t *testing.T) {
	repo := &fakeStatsRepository{listenCount: 2, trackCount: 1, albumCount: 1, artistCount: 1, activeDays: 1}
	cache := newTestCache()
	cache.Set(application.StatsCacheKeyPrefix+"q_UTC", "stale")
	svc := application.NewStatsService(application.StatsDeps{Repository: repo, Cache: cache})

	resp, err := svc.GetStats(context.Background(), "q", utcTimeframe())
	require.NoError(t, err)
	assert.Equal(t, int64(2), resp.ListenCount)
	assert.Equal(t, 1, repo.callCount("CountListens"))
}
