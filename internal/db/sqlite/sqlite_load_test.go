package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

const loadBenchBaseUnix = 1_700_000_000

// seedLoadCatalog creates n tracks with five listens each and returns track IDs.
func seedLoadCatalog(tb testing.TB, s *Sqlite, n int) []int32 {
	tb.Helper()
	ctx := context.Background()
	require.NoError(tb, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	trackIDs := make([]int32, 0, n)
	for i := range n {
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
			Name:    fmt.Sprintf("Load Artist %d", i),
			Aliases: []string{fmt.Sprintf("Load Artist Alias %d", i)},
		})
		require.NoError(tb, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     fmt.Sprintf("Load Album %d", i),
			ArtistIDs: []int32{artist.ID},
			Aliases:   []string{fmt.Sprintf("Load Album Alias %d", i)},
		})
		require.NoError(tb, err)
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     fmt.Sprintf("Load Track %d", i),
			AlbumID:   album.ID,
			ArtistIDs: []int32{artist.ID},
			Duration:  int32(60 + i),
		})
		require.NoError(tb, err)
		trackIDs = append(trackIDs, track.ID)
		for j := range 5 {
			require.NoError(tb, s.SaveListen(ctx, db.SaveListenOpts{
				TrackID: track.ID,
				Time:    time.Unix(int64(1000+i*10+j), 0),
				UserID:  1,
			}))
		}
	}
	return trackIDs
}

// mixedLoadOp exercises reads, direct writes and read-then-write transactions.
// op is unique per call, so listened_at timestamps never collide.
func mixedLoadOp(ctx context.Context, s *Sqlite, trackIDs []int32, op int64) error {
	trackID := trackIDs[op%int64(len(trackIDs))]
	saveListen := func(ctx context.Context) error {
		return s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: trackID,
			Time:    time.Unix(loadBenchBaseUnix+op, 0),
			UserID:  1,
			Client:  "load",
		})
	}
	opts := db.GetItemsOpts{Limit: 30, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime}}

	switch op % 8 {
	case 0:
		_, err := s.GetListensPaginated(ctx, opts)
		return err
	case 1:
		_, err := s.GetTopAlbumsPaginated(ctx, opts)
		return err
	case 2:
		_, err := s.SearchAlbums(ctx, "Load Album")
		return err
	case 3:
		_, err := s.GetTrack(ctx, db.GetTrackOpts{ID: trackID})
		return err
	case 4:
		_, err := s.GetTopTracksPaginated(ctx, opts)
		return err
	case 5:
		return saveListen(ctx)
	case 6:
		return s.WithinTx(ctx, func(ctx context.Context) error {
			return saveListen(ctx)
		})
	default:
		// Mirrors SubmitListen-style transactions that read before writing.
		return s.WithinTx(ctx, func(ctx context.Context) error {
			if _, err := s.GetTrack(ctx, db.GetTrackOpts{ID: trackID}); err != nil {
				return err
			}
			return saveListen(ctx)
		})
	}
}

func TestNewUsesWALAndBoundedPool(t *testing.T) {
	store, err := New(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	var journalMode string
	require.NoError(t, store.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode))
	require.Equal(t, "wal", strings.ToLower(journalMode))
	require.Equal(t, maxOpenConns, store.db.Stats().MaxOpenConnections)
}

func TestConcurrentReadWriteTransactions(t *testing.T) {
	store, err := New(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	const tracks = 20
	const workers = 16
	const iterations = 30
	trackIDs := seedLoadCatalog(t, store, tracks)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var opSeq atomic.Int64
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range iterations {
				op := opSeq.Add(1)
				if err := mixedLoadOp(ctx, store, trackIDs, op); err != nil {
					errs <- fmt.Errorf("worker %d iteration %d op %d: %w", worker, i, op, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	seedListens := int64(tracks * 5)
	var writeOps int64
	for op := int64(1); op <= opSeq.Load(); op++ {
		if op%8 >= 5 {
			writeOps++
		}
	}
	count, err := store.Count(`SELECT COUNT(*) FROM listens`)
	require.NoError(t, err)
	require.Equal(t, int(seedListens+writeOps), count)
}

func openBenchLoadStore(tb testing.TB, dir string, maxOpen int) *Sqlite {
	tb.Helper()
	dsn := filepath.Join(dir, "koito.db") + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_txlock=immediate"
	sqldb, err := sql.Open("sqlite", dsn)
	require.NoError(tb, err)
	sqldb.SetMaxOpenConns(maxOpen)
	sqldb.SetMaxIdleConns(maxOpen)
	require.NoError(tb, sqldb.Ping())
	require.NoError(tb, migrateDB(sqldb))
	store := &Sqlite{db: sqldb}
	tb.Cleanup(func() { store.Close(context.Background()) })
	return store
}

func BenchmarkMixedWorkload(b *testing.B) {
	configs := []struct {
		name string
		open func(testing.TB, string) *Sqlite
	}{
		{
			name: "MaxOpenConns1",
			open: func(tb testing.TB, dir string) *Sqlite { return openBenchLoadStore(tb, dir, 1) },
		},
		{
			name: "ProductionPool8",
			open: func(tb testing.TB, dir string) *Sqlite {
				store, err := New(dir)
				require.NoError(tb, err)
				tb.Cleanup(func() { store.Close(context.Background()) })
				return store
			},
		},
	}

	for _, cfg := range configs {
		b.Run(cfg.name, func(b *testing.B) {
			store := cfg.open(b, b.TempDir())
			trackIDs := seedLoadCatalog(b, store, 20)

			var seq atomic.Int64
			var errCount atomic.Int64
			var errMu sync.Mutex
			var firstErr error

			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				ctx := context.Background()
				for pb.Next() {
					op := seq.Add(1)
					if err := mixedLoadOp(ctx, store, trackIDs, op); err != nil {
						errCount.Add(1)
						errMu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						errMu.Unlock()
					}
				}
			})
			b.StopTimer()
			b.ReportMetric(float64(seq.Load()), "ops")
			errMu.Lock()
			first := firstErr
			errMu.Unlock()
			if n := errCount.Load(); n > 0 {
				b.Fatalf("%d errors, first: %v", n, first)
			}
		})
	}
}
