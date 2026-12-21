package query_test

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func testRequest(t *testing.T, target string, cookies ...*http.Cookie) *http.Request {
	t.Helper()
	nop := zerolog.Nop()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return logger.Inject(req, &nop)
}

func TestOptsFromRequestDefaultsAndValidation(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))

	t.Run("defaults", func(t *testing.T) {
		opts, err := query.OptsFromRequest(testRequest(t, "/items"))
		require.NoError(t, err)
		require.Equal(t, 100, opts.Limit)
		require.Equal(t, 1, opts.Page)
		require.Equal(t, 0, opts.ArtistID)
		require.Equal(t, 0, opts.AlbumID)
		require.Equal(t, 0, opts.TrackID)
		require.NotNil(t, opts.Timeframe.Timezone)
		require.Equal(t, db.Period(""), opts.Timeframe.Period)
	})

	t.Run("empty values use defaults", func(t *testing.T) {
		opts, err := query.OptsFromRequest(testRequest(t, "/items?limit=&page=&artist_id=&album_id=&track_id=&period=&year=&month=&week=&from=&to=&tz="))
		require.NoError(t, err)
		require.Equal(t, 100, opts.Limit)
		require.Equal(t, 1, opts.Page)
	})

	errTests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "limit zero", target: "/items?limit=0", want: "invalid limit parameter"},
		{name: "limit above max", target: "/items?limit=501", want: "invalid limit parameter"},
		{name: "limit non-numeric", target: "/items?limit=x", want: "invalid limit parameter"},
		{name: "page negative", target: "/items?page=-1", want: "invalid page parameter"},
		{name: "page non-numeric", target: "/items?page=x", want: "invalid page parameter"},
		{name: "artist id zero", target: "/items?artist_id=0", want: "invalid artist ID parameter"},
		{name: "album id above int32", target: "/items?album_id=2147483648", want: "invalid album ID parameter"},
		{name: "track id negative", target: "/items?track_id=-1", want: "invalid track ID parameter"},
		{name: "period invalid", target: "/items?period=hour", want: "invalid period parameter"},
		{name: "year invalid", target: "/items?year=0", want: "invalid year parameter"},
		{name: "month invalid", target: "/items?month=13", want: "invalid month parameter"},
		{name: "week invalid", target: "/items?week=54", want: "invalid week parameter"},
		{name: "from invalid", target: "/items?from=x", want: "invalid from parameter"},
		{name: "to invalid", target: "/items?to=x", want: "invalid to parameter"},
		{name: "tz invalid", target: "/items?tz=Not/A_Zone", want: "invalid tz parameter"},
	}
	for _, tt := range errTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := query.OptsFromRequest(testRequest(t, tt.target))
			require.EqualError(t, err, tt.want)
			var apiErr *httperr.Error
			require.ErrorAs(t, err, &apiErr)
			require.Equal(t, http.StatusBadRequest, apiErr.Status)
		})
	}
}

func TestTimeframeFromRequest(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))

	t.Run("parses all fields", func(t *testing.T) {
		tf, err := query.TimeframeFromRequest(testRequest(t, "/x?period=week&year=2024&month=2&week=5&from=10&to=20&tz=US/Eastern"))
		require.NoError(t, err)
		require.Equal(t, db.PeriodWeek, tf.Period)
		require.Equal(t, 2024, tf.Year)
		require.Equal(t, 2, tf.Month)
		require.Equal(t, 5, tf.Week)
		require.Equal(t, int64(10), tf.FromUnix)
		require.Equal(t, int64(20), tf.ToUnix)
		require.Equal(t, "America/New_York", tf.Timezone.String())
	})

	t.Run("timezone precedence and overrides", func(t *testing.T) {
		tests := []struct {
			name   string
			cookie string
			query  string
			want   string
		}{
			{name: "UTC override", query: "Zulu", want: "UTC"},
			{name: "legacy alias", query: "US/Pacific", want: "America/Los_Angeles"},
			{name: "cookie used", cookie: "Asia/Tokyo", want: "Asia/Tokyo"},
			{name: "query wins over cookie", cookie: "Asia/Tokyo", query: "Europe/Berlin", want: "Europe/Berlin"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				target := "/x"
				if tt.query != "" {
					target += "?tz=" + tt.query
				}
				req := testRequest(t, target)
				if tt.cookie != "" {
					req.AddCookie(&http.Cookie{Name: "tz", Value: tt.cookie})
				}
				tf, err := query.TimeframeFromRequest(req)
				require.NoError(t, err)
				require.NotNil(t, tf.Timezone)
				require.Equal(t, tt.want, tf.Timezone.String())
			})
		}
	})

	t.Run("invalid cookie falls back to local", func(t *testing.T) {
		req := testRequest(t, "/x")
		req.AddCookie(&http.Cookie{Name: "tz", Value: "Not/A_Zone"})
		tf, err := query.TimeframeFromRequest(req)
		require.NoError(t, err)
		require.Equal(t, time.Now().Location().String(), tf.Timezone.String())
	})
}

func TestTimeframeDefaults(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))

	t.Run("TimeframeDefaultAllTime", func(t *testing.T) {
		tf, err := query.TimeframeDefaultAllTime(testRequest(t, "/x"))
		require.NoError(t, err)
		require.Equal(t, db.PeriodAllTime, tf.Period)

		tf, err = query.TimeframeDefaultAllTime(testRequest(t, "/x?year=2024"))
		require.NoError(t, err)
		require.Equal(t, db.Period(""), tf.Period)
		require.Equal(t, 2024, tf.Year)

		tf, err = query.TimeframeDefaultAllTime(testRequest(t, "/x?period=day"))
		require.NoError(t, err)
		require.Equal(t, db.PeriodDay, tf.Period)
	})

	t.Run("OptsDefaultAllTime", func(t *testing.T) {
		opts, err := query.OptsDefaultAllTime(testRequest(t, "/x"))
		require.NoError(t, err)
		require.Equal(t, db.PeriodAllTime, opts.Timeframe.Period)

		opts, err = query.OptsDefaultAllTime(testRequest(t, "/x?limit=5&period=month"))
		require.NoError(t, err)
		require.Equal(t, 5, opts.Limit)
		require.Equal(t, db.PeriodMonth, opts.Timeframe.Period)
	})
}

func TestParseBuckets(t *testing.T) {
	n, err := query.ParseBuckets(testRequest(t, "/x?buckets=5"))
	require.NoError(t, err)
	require.Equal(t, 5, n)

	for _, target := range []string{"/x", "/x?buckets=x", "/x?buckets=1.5"} {
		_, err := query.ParseBuckets(testRequest(t, target))
		require.EqualError(t, err, "parameter 'buckets' must be an integer")
	}
	for _, target := range []string{"/x?buckets=0", "/x?buckets=-1"} {
		_, err := query.ParseBuckets(testRequest(t, target))
		require.EqualError(t, err, "parameter 'buckets' must be at least 1")
	}
}

func TestListenActivityOptsFromRequest(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))

	t.Run("defaults", func(t *testing.T) {
		opts, err := query.ListenActivityOptsFromRequest(testRequest(t, "/activity"))
		require.NoError(t, err)
		require.Equal(t, db.StepDay, opts.Step)
		require.Equal(t, db.DefaultRange, opts.Range)
		require.Zero(t, opts.Year)
		require.Zero(t, opts.Month)
		require.Zero(t, opts.ArtistID)
		require.Zero(t, opts.AlbumID)
		require.Zero(t, opts.TrackID)
		require.NotNil(t, opts.Timezone)
	})

	t.Run("frontend unfiltered query", func(t *testing.T) {
		opts, err := query.ListenActivityOptsFromRequest(testRequest(t, "/activity?step=day&range=252"))
		require.NoError(t, err)
		require.Equal(t, db.StepDay, opts.Step)
		require.Equal(t, 252, opts.Range)
		require.Zero(t, opts.Year)
		require.Zero(t, opts.Month)
		require.Zero(t, opts.ArtistID)
		require.Zero(t, opts.AlbumID)
		require.Zero(t, opts.TrackID)
	})

	t.Run("explicit values", func(t *testing.T) {
		opts, err := query.ListenActivityOptsFromRequest(testRequest(t, "/activity?range=4&step=WEEK&year=2024&month=6&artist_id=1&album_id=2&track_id=3&tz=UTC"))
		require.NoError(t, err)
		require.Equal(t, db.StepWeek, opts.Step)
		require.Equal(t, 4, opts.Range)
		require.Equal(t, 2024, opts.Year)
		require.Equal(t, 6, opts.Month)
		require.Equal(t, int32(1), opts.ArtistID)
		require.Equal(t, int32(2), opts.AlbumID)
		require.Equal(t, int32(3), opts.TrackID)
		require.Equal(t, time.UTC, opts.Timezone)
	})

	errTests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "range zero", target: "/activity?range=0", want: "invalid range parameter"},
		{name: "range non-numeric", target: "/activity?range=x", want: "invalid range parameter"},
		{name: "month without year", target: "/activity?month=6", want: "month parameter requires year parameter"},
		{name: "month invalid", target: "/activity?year=2024&month=13", want: "invalid month parameter"},
		{name: "year zero", target: "/activity?year=0", want: "invalid year parameter"},
		{name: "artist id zero", target: "/activity?artist_id=0", want: "invalid artist ID parameter"},
		{name: "album id zero", target: "/activity?album_id=0", want: "invalid album ID parameter"},
		{name: "track id zero", target: "/activity?track_id=0", want: "invalid track ID parameter"},
		{name: "step unknown", target: "/activity?step=hour", want: "invalid step parameter"},
		{name: "tz invalid", target: "/activity?tz=Not/A_Zone", want: "invalid tz parameter"},
	}
	for _, tt := range errTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := query.ListenActivityOptsFromRequest(testRequest(t, tt.target))
			require.EqualError(t, err, tt.want)
		})
	}
}
