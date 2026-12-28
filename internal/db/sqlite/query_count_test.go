package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
)

type countingDriver struct {
	counter *atomic.Int64
}

func (d *countingDriver) Open(name string) (driver.Conn, error) {
	base, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer func() { _ = base.Close() }()
	conn, err := base.Driver().Open(name)
	if err != nil {
		return nil, err
	}
	return &countingConn{Conn: conn, counter: d.counter}, nil
}

type countingConnector struct {
	dsn     string
	driver  *countingDriver
	counter *atomic.Int64
}

func (c *countingConnector) Connect(context.Context) (driver.Conn, error) {
	return c.driver.Open(c.dsn)
}

func (c *countingConnector) Driver() driver.Driver {
	return c.driver
}

type countingConn struct {
	driver.Conn
	counter *atomic.Int64
}

func (c *countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.counter.Add(1)
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, errors.New("countingConn: base connection does not implement QueryerContext")
	}
	return queryer.QueryContext(ctx, query, args)
}

func (c *countingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.counter.Add(1)
	execer, ok := c.Conn.(driver.ExecerContext)
	if !ok {
		return nil, errors.New("countingConn: base connection does not implement ExecerContext")
	}
	return execer.ExecContext(ctx, query, args)
}

func (c *countingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	preparer, ok := c.Conn.(driver.ConnPrepareContext)
	if !ok {
		return c.Prepare(query)
	}
	return preparer.PrepareContext(ctx, query)
}

func (c *countingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	beginner, ok := c.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, errors.New("countingConn: base connection does not implement ConnBeginTx")
	}
	return beginner.BeginTx(ctx, opts)
}

func (c *countingConn) Ping(ctx context.Context) error {
	if pinger, ok := c.Conn.(driver.Pinger); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

func (c *countingConn) CheckNamedValue(nv *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

func newCountingStore(t *testing.T) (*Sqlite, *atomic.Int64) {
	t.Helper()
	counter := &atomic.Int64{}
	d := &countingDriver{counter: counter}
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", uuid.New().String())
	sqldb := sql.OpenDB(&countingConnector{dsn: dsn, driver: d, counter: counter})
	sqldb.SetMaxOpenConns(1)
	require.NoError(t, sqldb.Ping())
	require.NoError(t, migrateDB(sqldb))
	store := &Sqlite{db: sqldb}
	t.Cleanup(func() { store.Close(context.Background()) })
	counter.Store(0)
	return store, counter
}

func seedCatalog(t *testing.T, s *Sqlite, n int, withImage bool) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	for i := range n {
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
			Name:    fmt.Sprintf("Artist %d", i),
			Aliases: []string{fmt.Sprintf("Artist Alias %d", i)},
		})
		require.NoError(t, err)
		albumOpts := db.SaveAlbumOpts{
			Title:     fmt.Sprintf("Album %d", i),
			ArtistIDs: []int32{artist.ID},
			Aliases:   []string{fmt.Sprintf("Album Alias %d", i)},
		}
		if withImage {
			albumOpts.Image = uuid.New()
			albumOpts.ImageSrc = "https://images.example/album.jpg"
		}
		album, err := s.SaveAlbum(ctx, albumOpts)
		require.NoError(t, err)
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     fmt.Sprintf("Track %d", i),
			AlbumID:   album.ID,
			ArtistIDs: []int32{artist.ID},
			Duration:  60 + int32(i),
			Aliases:   []string{fmt.Sprintf("Track Alias %d", i)},
		})
		require.NoError(t, err)
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: track.ID,
			Time:    time.Unix(int64(1000+i), 0),
			UserID:  1,
			Client:  fmt.Sprintf("client-%d", i),
		}))
	}
}

func TestListTopAndSearchQueriesAreBatched(t *testing.T) {
	ctx := context.Background()
	opts := db.GetItemsOpts{Limit: 50, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime}}

	tests := []struct {
		name        string
		withImage   bool
		wantQueries int64
		run         func(t *testing.T, s *Sqlite, n int)
	}{
		{
			name:        "GetListensPaginated",
			withImage:   true,
			wantQueries: 3,
			run: func(t *testing.T, s *Sqlite, n int) {
				page, err := s.GetListensPaginated(ctx, opts)
				require.NoError(t, err)
				require.Len(t, page.Items, n)
				for _, item := range page.Items {
					require.Len(t, item.Track.Artists, 1)
					assert.NotEmpty(t, item.Track.Image.Small)
				}
			},
		},
		{
			name:        "GetTopArtistsPaginated",
			wantQueries: 1,
			run: func(t *testing.T, s *Sqlite, n int) {
				page, err := s.GetTopArtistsPaginated(ctx, opts)
				require.NoError(t, err)
				require.Len(t, page.Items, n)
				assert.Equal(t, int64(n), page.TotalCount)
			},
		},
		{
			name:        "GetTopAlbumsPaginated",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				page, err := s.GetTopAlbumsPaginated(ctx, opts)
				require.NoError(t, err)
				require.Len(t, page.Items, n)
				for _, item := range page.Items {
					require.Len(t, item.Item.Artists, 1)
				}
			},
		},
		{
			name:        "GetTopTracksPaginated",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				page, err := s.GetTopTracksPaginated(ctx, opts)
				require.NoError(t, err)
				require.Len(t, page.Items, n)
				for _, item := range page.Items {
					require.Len(t, item.Item.Artists, 1)
				}
			},
		},
		{
			name:        "SearchArtists",
			wantQueries: 1,
			run: func(t *testing.T, s *Sqlite, n int) {
				artists, err := s.SearchArtists(ctx, "Artist")
				require.NoError(t, err)
				require.Len(t, artists, n)
			},
		},
		{
			name:        "SearchAlbums",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				albums, err := s.SearchAlbums(ctx, "Album")
				require.NoError(t, err)
				require.Len(t, albums, n)
				for _, album := range albums {
					require.Len(t, album.Artists, 1)
				}
			},
		},
		{
			name:        "SearchTracks",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				tracks, err := s.SearchTracks(ctx, "Track")
				require.NoError(t, err)
				require.Len(t, tracks, n)
				for _, track := range tracks {
					require.Len(t, track.Artists, 1)
				}
			},
		},
		{
			name:        "AlbumsWithoutImages",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				albums, err := s.AlbumsWithoutImages(ctx, 0)
				require.NoError(t, err)
				require.Len(t, albums, n)
				for _, album := range albums {
					require.Len(t, album.Artists, 1)
				}
			},
		},
		{
			name:        "ArtistsWithoutImages",
			wantQueries: 2,
			run: func(t *testing.T, s *Sqlite, n int) {
				artists, err := s.ArtistsWithoutImages(ctx, 0)
				require.NoError(t, err)
				require.Len(t, artists, n)
				for _, artist := range artists {
					assert.Len(t, artist.Aliases, 2)
				}
			},
		},
		{
			name:        "GetExportPage",
			wantQueries: 5,
			run: func(t *testing.T, s *Sqlite, n int) {
				items, err := s.GetExportPage(ctx, db.GetExportPageOpts{
					UserID:     1,
					ListenedAt: time.Unix(0, 0),
					TrackID:    0,
					Limit:      100,
				})
				require.NoError(t, err)
				require.Len(t, items, n)
				for _, item := range items {
					assert.Len(t, item.TrackAliases, 2)
					assert.Len(t, item.ReleaseAliases, 2)
					require.Len(t, item.Artists, 1)
					assert.Len(t, item.Artists[0].Aliases, 2)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			counts := make(map[int]int64, 2)
			for _, n := range []int{1, 5} {
				store, counter := newCountingStore(t)
				seedCatalog(t, store, n, tc.withImage)
				counter.Store(0)
				tc.run(t, store, n)
				counts[n] = counter.Load()
			}
			assert.Equal(t, counts[1], counts[5], "query count must not grow with the number of rows")
			assert.Equal(t, tc.wantQueries, counts[1])
		})
	}
}

func TestGenerateSummaryQueryCountIsFixed(t *testing.T) {
	ctx := context.Background()
	opts := db.Timeframe{Period: db.PeriodAllTime}

	counts := make(map[int]int64, 2)
	for _, n := range []int{1, 5} {
		store, counter := newCountingStore(t)
		seedCatalog(t, store, n, false)
		svc := application.NewAnalyticsService(application.AnalyticsDeps{Repository: store})

		counter.Store(0)
		summary, err := svc.GenerateSummary(ctx, opts)
		require.NoError(t, err)
		counts[n] = counter.Load()

		assert.Equal(t, n, summary.Plays)
		assert.Equal(t, n, summary.UniqueTracks)
		assert.Equal(t, n, summary.UniqueAlbums)
		assert.Equal(t, n, summary.UniqueArtists)
		require.Len(t, summary.TopArtists, n)
		require.Len(t, summary.TopAlbums, n)
		require.Len(t, summary.TopTracks, n)
		assert.Equal(t, int64(1), summary.TopArtists[0].Item.ListenCount)
		assert.Equal(t, int64(60), summary.TopArtists[0].Item.TimeListened)
		assert.Equal(t, int64(1), summary.TopAlbums[0].Item.ListenCount)
		assert.Equal(t, int64(60), summary.TopAlbums[0].Item.TimeListened)
		assert.Equal(t, int64(1), summary.TopTracks[0].Item.ListenCount)
		assert.Equal(t, int64(60), summary.TopTracks[0].Item.TimeListened)
	}

	assert.Equal(t, counts[1], counts[5], "summary query count must not depend on top-list item count")
	assert.Equal(t, int64(16), counts[1])
}

type emptyImageProvider struct {
	artistCalls int
	albumCalls  int
}

func (p *emptyImageProvider) GetArtistImage(context.Context, ports.ArtistImageOpts) (string, error) {
	p.artistCalls++
	return "", nil
}

func (p *emptyImageProvider) GetAlbumImage(context.Context, ports.AlbumImageOpts) (string, error) {
	p.albumCalls++
	return "", nil
}

func (p *emptyImageProvider) ValidateImageURL(context.Context, string) error { return nil }

func (p *emptyImageProvider) Shutdown() {}

func TestMissingImageBackfillQueriesAreFixed(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		run  func(*application.ImageService) error
	}{
		{
			name: "artists",
			run:  func(svc *application.ImageService) error { return svc.FetchMissingArtistImages(ctx) },
		},
		{
			name: "albums",
			run:  func(svc *application.ImageService) error { return svc.FetchMissingAlbumImages(ctx) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			counts := make(map[int]int64, 2)
			for _, n := range []int{1, 5} {
				store, counter := newCountingStore(t)
				seedCatalog(t, store, n, false)
				provider := &emptyImageProvider{}
				svc := application.NewImageService(application.ImageDeps{
					Repository:    store,
					ImageProvider: provider,
				})
				counter.Store(0)
				require.NoError(t, tc.run(svc))
				counts[n] = counter.Load()
				if tc.name == "artists" {
					assert.Equal(t, n, provider.artistCalls)
				} else {
					assert.Equal(t, n, provider.albumCalls)
				}
			}
			assert.Equal(t, counts[1], counts[5], "backfill query count must not grow with the number of items")
			assert.Equal(t, int64(3), counts[1])
		})
	}
}

func TestImagesWithAssociationsIsOneQuery(t *testing.T) {
	store, counter := newCountingStore(t)
	ctx := context.Background()
	artistImage := uuid.New()
	releaseImage := uuid.New()
	missingImage := uuid.New()
	require.NoError(t, store.Exec(
		`INSERT INTO artists(id, image) VALUES (1, ?), (2, ?)`,
		artistImage.String(), uuid.New().String()))
	require.NoError(t, store.Exec(
		`INSERT INTO releases(id, image) VALUES (1, ?)`,
		releaseImage.String()))

	counter.Store(0)
	got, err := store.ImagesWithAssociations(ctx, []uuid.UUID{artistImage, releaseImage, missingImage, artistImage})
	require.NoError(t, err)
	assert.Equal(t, int64(1), counter.Load())
	assert.True(t, got[artistImage])
	assert.True(t, got[releaseImage])
	assert.False(t, got[missingImage])
}
