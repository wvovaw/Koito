package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db"
)

func TestOptsFromRequest(t *testing.T) {
	localTZ := time.Now().Location().String()
	tests := []struct {
		name   string
		target string
		want   db.GetItemsOpts
		tz     string
	}{
		{
			name:   "defaults",
			target: "/items",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "limit at maximum is kept",
			target: "/items?limit=500",
			want:   db.GetItemsOpts{Limit: 500, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "limit above maximum falls back to default",
			target: "/items?limit=501",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "non numeric limit falls back to default",
			target: "/items?limit=abc",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "zero and negative limits currently pass through",
			target: "/items?limit=-5",
			want:   db.GetItemsOpts{Limit: -5, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "page zero negative and invalid default to one",
			target: "/items?page=0",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "negative page defaults to one",
			target: "/items?page=-2",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "invalid page defaults to one",
			target: "/items?page=abc",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			tz:     localTZ,
		},
		{
			name:   "page two",
			target: "/items?page=2&limit=25",
			want:   db.GetItemsOpts{Limit: 25, Page: 2},
			tz:     localTZ,
		},
		{
			name:   "period day",
			target: "/items?period=day",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodDay}},
			tz:     localTZ,
		},
		{
			name:   "period week",
			target: "/items?period=week",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodWeek}},
			tz:     localTZ,
		},
		{
			name:   "period month",
			target: "/items?period=month",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodMonth}},
			tz:     localTZ,
		},
		{
			name:   "period all time",
			target: "/items?period=all_time",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime}},
			tz:     localTZ,
		},
		{
			name:   "ids and timeframe",
			target: "/items?artist_id=1&album_id=2&track_id=3&period=year&year=2024&month=11&week=45&from=100&to=200&tz=UTC",
			want: db.GetItemsOpts{
				Limit:    100,
				Page:     1,
				ArtistID: 1,
				AlbumID:  2,
				TrackID:  3,
				Timeframe: db.Timeframe{
					Period:   db.PeriodYear,
					Year:     2024,
					Month:    11,
					Week:     45,
					FromUnix: 100,
					ToUnix:   200,
				},
			},
			tz: "UTC",
		},
		{
			name:   "invalid numeric timeframe and ids become zero",
			target: "/items?artist_id=abc&album_id=x&track_id=-&year=2024x&month=x&week=x&from=x&to=x",
			want: db.GetItemsOpts{
				Limit: 100,
				Page:  1,
				Timeframe: db.Timeframe{
					Period: db.Period(""),
				},
			},
			tz: localTZ,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			got := handlers.OptsFromRequest(req)

			assert.Equal(t, tc.want.Limit, got.Limit)
			assert.Equal(t, tc.want.Page, got.Page)
			assert.Equal(t, tc.want.ArtistID, got.ArtistID)
			assert.Equal(t, tc.want.AlbumID, got.AlbumID)
			assert.Equal(t, tc.want.TrackID, got.TrackID)
			assert.Equal(t, tc.want.Timeframe.Period, got.Timeframe.Period)
			assert.Equal(t, tc.want.Timeframe.Year, got.Timeframe.Year)
			assert.Equal(t, tc.want.Timeframe.Month, got.Timeframe.Month)
			assert.Equal(t, tc.want.Timeframe.Week, got.Timeframe.Week)
			assert.Equal(t, tc.want.Timeframe.FromUnix, got.Timeframe.FromUnix)
			assert.Equal(t, tc.want.Timeframe.ToUnix, got.Timeframe.ToUnix)
			require.NotNil(t, got.Timeframe.Timezone)
			assert.Equal(t, tc.tz, got.Timeframe.Timezone.String())
		})
	}
}

func TestTimeframeFromRequest(t *testing.T) {
	t.Run("parses numeric fields and raw period", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/x?period=month&year=2023&month=4&week=14&from=10&to=20&tz=UTC", nil)
		tf := handlers.TimeframeFromRequest(req)

		assert.Equal(t, db.PeriodMonth, tf.Period)
		assert.Equal(t, 2023, tf.Year)
		assert.Equal(t, 4, tf.Month)
		assert.Equal(t, 14, tf.Week)
		assert.Equal(t, int64(10), tf.FromUnix)
		assert.Equal(t, int64(20), tf.ToUnix)
		require.NotNil(t, tf.Timezone)
		assert.Equal(t, "UTC", tf.Timezone.String())
	})

	t.Run("invalid numeric fields become zero", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/x?year=abc&month=1.5&week=x&from=x&to=x", nil)
		tf := handlers.TimeframeFromRequest(req)

		assert.Zero(t, tf.Year)
		assert.Zero(t, tf.Month)
		assert.Zero(t, tf.Week)
		assert.Zero(t, tf.FromUnix)
		assert.Zero(t, tf.ToUnix)
	})
}

func TestTimeframeFromRequestTimezone(t *testing.T) {
	localTZ := time.Now().Location().String()
	tzCases := []struct {
		name   string
		query  string
		cookie string
		want   string
	}{
		{name: "UTC", query: "UTC", want: "UTC"},
		{name: "Etc/UTC override", query: "Etc/UTC", want: "UTC"},
		{name: "GMT override", query: "GMT", want: "UTC"},
		{name: "Zulu override", query: "Zulu", want: "UTC"},
		{name: "IANA name", query: "America/New_York", want: "America/New_York"},
		{name: "US/Eastern override", query: "US/Eastern", want: "America/New_York"},
		{name: "America/Montreal override", query: "America/Montreal", want: "America/Toronto"},
		{name: "Asia/Calcutta override", query: "Asia/Calcutta", want: "Asia/Kolkata"},
		{name: "Europe/Kiev override", query: "Europe/Kiev", want: "Europe/Kyiv"},
		{name: "GB override", query: "GB", want: "Europe/London"},
		{name: "Australia/ACT override", query: "Australia/ACT", want: "Australia/Sydney"},
		{name: "Japan override", query: "Japan", want: "Asia/Tokyo"},
		{name: "Local keyword", query: "Local", want: localTZ},
		{name: "invalid query falls back to local", query: "Not/A_Zone", want: localTZ},
		{name: "empty query falls back to local", want: localTZ},
		{name: "cookie used when query missing", cookie: "Asia/Tokyo", want: "Asia/Tokyo"},
		{name: "cookie legacy override", cookie: "US/Pacific", want: "America/Los_Angeles"},
		{name: "invalid cookie falls back to local", cookie: "Not/A_Zone", want: localTZ},
		{name: "query wins over cookie", query: "Europe/Berlin", cookie: "Asia/Tokyo", want: "Europe/Berlin"},
		{name: "invalid query still prefers valid cookie", query: "Not/A_Zone", cookie: "Asia/Tokyo", want: "Asia/Tokyo"},
	}

	for _, tc := range tzCases {
		t.Run(tc.name, func(t *testing.T) {
			target := "/x"
			if tc.query != "" {
				target += "?tz=" + url.QueryEscape(tc.query)
			}
			req := httptest.NewRequest(http.MethodGet, target, nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "tz", Value: tc.cookie})
			}

			tf := handlers.TimeframeFromRequest(req)
			require.NotNil(t, tf.Timezone)
			assert.Equal(t, tc.want, tf.Timezone.String())
		})
	}
}
