package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	return loc
}

func newListenActivityStore(t *testing.T, listens ...time.Time) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)

	for i, ts := range listens {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: track.ID,
			Time:    ts,
			UserID:  1,
			Client:  fmt.Sprintf("client-%d", i),
		}))
	}
	return s
}

func TestGetActiveDays(t *testing.T) {
	tokyo := mustLoadLocation(t, "Asia/Tokyo")
	kolkata := mustLoadLocation(t, "Asia/Kolkata")
	kathmandu := mustLoadLocation(t, "Asia/Kathmandu")
	ny := mustLoadLocation(t, "America/New_York")
	fixedNegative := time.FixedZone("UTC-3:30", -(3*3600 + 30*60))

	utcDate := func(y int, m time.Month, d, h, min, sec int) time.Time {
		return time.Date(y, m, d, h, min, sec, 0, time.UTC)
	}

	tests := []struct {
		name    string
		now     time.Time
		zone    *time.Location
		listens []time.Time
		want    int
	}{
		{
			name: "empty",
			now:  utcDate(2024, 6, 15, 12, 0, 0),
			zone: time.UTC,
			want: 0,
		},
		{
			name: "nil timezone falls back to UTC",
			now:  utcDate(2024, 6, 15, 12, 0, 0),
			zone: nil,
			listens: []time.Time{
				utcDate(2024, 6, 14, 12, 0, 0),
				utcDate(2024, 6, 15, 12, 0, 0),
			},
			want: 2,
		},
		{
			name: "utc groups by day",
			now:  utcDate(2024, 6, 15, 12, 0, 0),
			zone: time.UTC,
			listens: []time.Time{
				utcDate(2024, 6, 14, 0, 0, 0),
				utcDate(2024, 6, 14, 23, 59, 59),
				utcDate(2024, 6, 15, 0, 0, 0),
			},
			want: 2,
		},
		{
			name: "utc excludes tomorrow local midnight",
			now:  utcDate(2024, 6, 15, 12, 0, 0),
			zone: time.UTC,
			listens: []time.Time{
				utcDate(2024, 6, 14, 23, 59, 59),
				utcDate(2024, 6, 15, 0, 0, 0),
				utcDate(2024, 6, 15, 23, 59, 59),
				utcDate(2024, 6, 16, 0, 0, 0),
			},
			want: 2,
		},
		{
			name: "positive offset splits UTC day",
			now:  utcDate(2024, 3, 12, 12, 0, 0),
			zone: tokyo,
			listens: []time.Time{
				utcDate(2024, 3, 10, 14, 30, 0),
				utcDate(2024, 3, 10, 15, 30, 0),
			},
			want: 2,
		},
		{
			name: "same timestamps in UTC stay one day",
			now:  utcDate(2024, 3, 12, 12, 0, 0),
			zone: time.UTC,
			listens: []time.Time{
				utcDate(2024, 3, 10, 14, 30, 0),
				utcDate(2024, 3, 10, 15, 30, 0),
			},
			want: 1,
		},
		{
			name: "negative offset splits UTC day",
			now:  utcDate(2024, 1, 16, 12, 0, 0),
			zone: ny,
			listens: []time.Time{
				utcDate(2024, 1, 15, 4, 30, 0),
				utcDate(2024, 1, 15, 5, 30, 0),
			},
			want: 2,
		},
		{
			name: "fractional positive offset 30m",
			now:  utcDate(2024, 6, 12, 12, 0, 0),
			zone: kolkata,
			listens: []time.Time{
				utcDate(2024, 6, 10, 18, 15, 0),
				utcDate(2024, 6, 10, 18, 45, 0),
			},
			want: 2,
		},
		{
			name: "fractional positive offset 45m",
			now:  utcDate(2024, 6, 12, 12, 0, 0),
			zone: kathmandu,
			listens: []time.Time{
				utcDate(2024, 6, 10, 18, 10, 0),
				utcDate(2024, 6, 10, 18, 20, 0),
			},
			want: 2,
		},
		{
			name: "fixed negative fractional offset",
			now:  utcDate(2024, 6, 11, 12, 0, 0),
			zone: fixedNegative,
			listens: []time.Time{
				utcDate(2024, 6, 10, 3, 20, 0),
				utcDate(2024, 6, 10, 3, 40, 0),
			},
			want: 2,
		},
		{
			name: "dst spring forward uses actual offset",
			now:  utcDate(2024, 3, 12, 12, 0, 0),
			zone: ny,
			listens: []time.Time{
				utcDate(2024, 3, 10, 4, 30, 0), // Mar 9 23:30 EST
				utcDate(2024, 3, 10, 16, 0, 0), // Mar 10 12:00 EDT
				utcDate(2024, 3, 11, 4, 30, 0), // Mar 11 00:30 EDT
			},
			want: 3,
		},
		{
			name: "dst spring forward in UTC",
			now:  utcDate(2024, 3, 12, 12, 0, 0),
			zone: time.UTC,
			listens: []time.Time{
				utcDate(2024, 3, 10, 4, 30, 0),
				utcDate(2024, 3, 10, 16, 0, 0),
				utcDate(2024, 3, 11, 4, 30, 0),
			},
			want: 2,
		},
		{
			name: "dst fall back uses actual offset",
			now:  utcDate(2024, 11, 5, 12, 0, 0),
			zone: ny,
			listens: []time.Time{
				utcDate(2024, 11, 3, 4, 30, 0), // Nov 3 00:30 EDT
				utcDate(2024, 11, 3, 6, 30, 0), // Nov 3 01:30 EST
				utcDate(2024, 11, 4, 4, 30, 0), // Nov 3 23:30 EST
			},
			want: 1,
		},
		{
			name: "dst fall back in UTC",
			now:  utcDate(2024, 11, 5, 12, 0, 0),
			zone: time.UTC,
			listens: []time.Time{
				utcDate(2024, 11, 3, 4, 30, 0),
				utcDate(2024, 11, 3, 6, 30, 0),
				utcDate(2024, 11, 4, 4, 30, 0),
			},
			want: 2,
		},
		{
			name: "local day boundaries in Tokyo",
			now:  utcDate(2024, 6, 15, 11, 0, 0), // Jun 15 20:00 JST
			zone: tokyo,
			listens: []time.Time{
				utcDate(2024, 6, 14, 14, 59, 59), // Jun 14 23:59:59 JST
				utcDate(2024, 6, 14, 15, 0, 0),   // Jun 15 00:00:00 JST
				utcDate(2024, 6, 15, 14, 59, 59), // Jun 15 23:59:59 JST
				utcDate(2024, 6, 15, 15, 0, 0),   // Jun 16 00:00:00 JST (excluded)
			},
			want: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newListenActivityStore(t, tc.listens...)
			got, err := s.getActiveDays(context.Background(), tc.zone, tc.now)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

type errRowsConnector struct {
	err    error
	closed *bool
}

func (c *errRowsConnector) Connect(context.Context) (driver.Conn, error) {
	return &errRowsConn{err: c.err, closed: c.closed}, nil
}

func (c *errRowsConnector) Driver() driver.Driver { return errRowsDriver{} }

type errRowsDriver struct{}

func (errRowsDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("errRowsDriver: Open not implemented")
}

type errRowsConn struct {
	err    error
	closed *bool
}

func (c *errRowsConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("errRowsConn: Prepare not implemented")
}

func (c *errRowsConn) Close() error { return nil }

func (c *errRowsConn) Begin() (driver.Tx, error) {
	return nil, errors.New("errRowsConn: Begin not implemented")
}

func (c *errRowsConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &errRows{err: c.err, closed: c.closed}, nil
}

type errRows struct {
	err    error
	closed *bool
	yield  bool
}

func (r *errRows) Columns() []string { return []string{"listened_at"} }

func (r *errRows) Close() error {
	*r.closed = true
	return nil
}

func (r *errRows) Next(dest []driver.Value) error {
	if !r.yield {
		r.yield = true
		dest[0] = int64(1710000000)
		return nil
	}
	return r.err
}

func TestGetActiveDaysRowsErrClosesRows(t *testing.T) {
	sentinel := errors.New("iterate failed")
	closed := false
	sqldb := sql.OpenDB(&errRowsConnector{err: sentinel, closed: &closed})
	s := &Sqlite{db: sqldb}
	t.Cleanup(func() { s.Close(context.Background()) })

	got, err := s.getActiveDays(context.Background(), time.UTC, time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC))
	require.ErrorIs(t, err, sentinel)
	assert.Contains(t, err.Error(), "GetActiveDays: rows:")
	assert.Equal(t, 0, got)
	assert.True(t, closed, "rows must be closed after iteration error")
}

func TestGetActiveDaysContextCanceled(t *testing.T) {
	s := newListenActivityStore(t, time.Date(2024, 6, 14, 12, 0, 0, 0, time.UTC))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := s.getActiveDays(ctx, time.UTC, time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC))
	require.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, err.Error(), "GetActiveDays:")
}
