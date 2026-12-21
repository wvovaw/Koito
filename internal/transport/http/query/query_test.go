package query_test

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
	"github.com/gabehf/koito/internal/transport/http/query"
)

func loadTestConfig(f *testing.F) {
	f.Helper()
	if err := cfg.Load(func(string) string { return "" }, "test"); err != nil {
		f.Fatalf("load test config: %v", err)
	}
}

func TestOptsFromRequestFuzzSeeds(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))

	nop := zerolog.Nop()
	req := httptest.NewRequest(http.MethodGet, "/items?limit=25&page=0&period=WEEK&year=2024&month=2&week=5&from=10&to=20&tz=US/Eastern", nil)
	req = logger.Inject(req, &nop)
	opts, err := query.OptsFromRequest(req)
	require.NoError(t, err)
	require.Equal(t, 25, opts.Limit)
	require.Equal(t, 1, opts.Page)
	require.Equal(t, db.PeriodWeek, opts.Timeframe.Period)
	require.Equal(t, 2024, opts.Timeframe.Year)
	require.Equal(t, 2, opts.Timeframe.Month)
	require.Equal(t, 5, opts.Timeframe.Week)
	require.Equal(t, int64(10), opts.Timeframe.FromUnix)
	require.Equal(t, int64(20), opts.Timeframe.ToUnix)
	require.NotNil(t, opts.Timeframe.Timezone)
	require.Equal(t, "America/New_York", opts.Timeframe.Timezone.String())
}

func FuzzOptsFromRequest(f *testing.F) {
	loadTestConfig(f)
	for _, seed := range []string{
		"",
		"limit=1",
		"limit=500",
		"limit=0",
		"limit=501",
		"limit=abc",
		"page=0",
		"page=-1",
		"page=2&limit=25",
		"period=day",
		"period=ALL_TIME",
		"period=quarter",
		"year=2024&month=12&week=53&from=-1&to=999999999999999999999999",
		"artist_id=1&album_id=2&track_id=3",
		"artist_id=0&album_id=-1&track_id=2147483648",
		"tz=UTC",
		"tz=US/Eastern",
		"tz=Not/A_Zone",
		"tz=Local",
		"limit=1&limit=2",
		"&&&",
		"period=%zz",
	} {
		f.Add(seed)
	}

	nop := zerolog.Nop()
	f.Fuzz(func(t *testing.T, rawQuery string) {
		req := httptest.NewRequest(http.MethodGet, "/items", nil)
		req.URL.RawQuery = rawQuery
		req = logger.Inject(req, &nop)

		opts, err := query.OptsFromRequest(req)
		if err != nil {
			var apiErr *httperr.Error
			require.ErrorAs(t, err, &apiErr)
			require.Equal(t, http.StatusBadRequest, apiErr.Status)
			return
		}

		require.GreaterOrEqual(t, opts.Limit, 1)
		require.LessOrEqual(t, opts.Limit, query.MaximumLimit)
		require.GreaterOrEqual(t, opts.Page, 1)
		require.GreaterOrEqual(t, opts.ArtistID, 0)
		require.LessOrEqual(t, opts.ArtistID, math.MaxInt32)
		require.GreaterOrEqual(t, opts.AlbumID, 0)
		require.LessOrEqual(t, opts.AlbumID, math.MaxInt32)
		require.GreaterOrEqual(t, opts.TrackID, 0)
		require.LessOrEqual(t, opts.TrackID, math.MaxInt32)

		switch opts.Timeframe.Period {
		case "", db.PeriodDay, db.PeriodWeek, db.PeriodMonth, db.PeriodYear, db.PeriodAllTime:
		default:
			t.Fatalf("unexpected period %q", opts.Timeframe.Period)
		}
		require.GreaterOrEqual(t, opts.Timeframe.Year, 0)
		require.GreaterOrEqual(t, opts.Timeframe.Month, 0)
		require.LessOrEqual(t, opts.Timeframe.Month, 12)
		require.GreaterOrEqual(t, opts.Timeframe.Week, 0)
		require.LessOrEqual(t, opts.Timeframe.Week, 53)
		require.NotNil(t, opts.Timeframe.Timezone)
	})
}
