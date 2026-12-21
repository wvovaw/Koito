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
	useTestConfig(t)
	localTZ := time.Now().Location().String()
	tests := []struct {
		name    string
		target  string
		want    db.GetItemsOpts
		wantTZ  string
		wantErr string
	}{
		{
			name:   "defaults",
			target: "/items",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			wantTZ: localTZ,
		},
		{
			name:   "empty query values use defaults",
			target: "/items?limit=&page=&period=&year=&month=&week=&from=&to=&artist_id=&album_id=&track_id=&tz=",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			wantTZ: localTZ,
		},
		{
			name:   "limit at minimum is kept",
			target: "/items?limit=1",
			want:   db.GetItemsOpts{Limit: 1, Page: 1},
			wantTZ: localTZ,
		},
		{
			name:   "limit at maximum is kept",
			target: "/items?limit=500",
			want:   db.GetItemsOpts{Limit: 500, Page: 1},
			wantTZ: localTZ,
		},
		{name: "zero limit is invalid", target: "/items?limit=0", wantErr: "invalid limit parameter"},
		{name: "negative limit is invalid", target: "/items?limit=-5", wantErr: "invalid limit parameter"},
		{name: "limit above maximum is invalid", target: "/items?limit=501", wantErr: "invalid limit parameter"},
		{name: "non numeric limit is invalid", target: "/items?limit=abc", wantErr: "invalid limit parameter"},
		{
			name:   "page two",
			target: "/items?page=2&limit=25",
			want:   db.GetItemsOpts{Limit: 25, Page: 2},
			wantTZ: localTZ,
		},
		{
			name:   "page zero is a transitional alias for one",
			target: "/items?page=0",
			want:   db.GetItemsOpts{Limit: 100, Page: 1},
			wantTZ: localTZ,
		},
		{name: "negative page is invalid", target: "/items?page=-2", wantErr: "invalid page parameter"},
		{name: "non numeric page is invalid", target: "/items?page=abc", wantErr: "invalid page parameter"},
		{
			name:   "period day",
			target: "/items?period=day",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodDay}},
			wantTZ: localTZ,
		},
		{
			name:   "period week",
			target: "/items?period=week",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodWeek}},
			wantTZ: localTZ,
		},
		{
			name:   "period month",
			target: "/items?period=month",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodMonth}},
			wantTZ: localTZ,
		},
		{
			name:   "period year",
			target: "/items?period=year",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodYear}},
			wantTZ: localTZ,
		},
		{
			name:   "period all time",
			target: "/items?period=all_time",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodAllTime}},
			wantTZ: localTZ,
		},
		{
			name:   "period is case insensitive",
			target: "/items?period=WEEK",
			want:   db.GetItemsOpts{Limit: 100, Page: 1, Timeframe: db.Timeframe{Period: db.PeriodWeek}},
			wantTZ: localTZ,
		},
		{name: "unknown period is invalid", target: "/items?period=hour", wantErr: "invalid period parameter"},
		{name: "year zero is invalid", target: "/items?year=0", wantErr: "invalid year parameter"},
		{name: "non numeric year is invalid", target: "/items?year=2024x", wantErr: "invalid year parameter"},
		{name: "month zero is invalid", target: "/items?month=0", wantErr: "invalid month parameter"},
		{name: "month above twelve is invalid", target: "/items?month=13", wantErr: "invalid month parameter"},
		{name: "week zero is invalid", target: "/items?week=0", wantErr: "invalid week parameter"},
		{name: "week above fifty three is invalid", target: "/items?week=54", wantErr: "invalid week parameter"},
		{name: "non numeric from is invalid", target: "/items?from=x", wantErr: "invalid from parameter"},
		{name: "non numeric to is invalid", target: "/items?to=x", wantErr: "invalid to parameter"},
		{name: "zero artist id is invalid", target: "/items?artist_id=0", wantErr: "invalid artist ID parameter"},
		{name: "negative album id is invalid", target: "/items?album_id=-1", wantErr: "invalid album ID parameter"},
		{name: "non numeric track id is invalid", target: "/items?track_id=x", wantErr: "invalid track ID parameter"},
		{name: "invalid tz query is invalid", target: "/items?tz=Not/A_Zone", wantErr: "invalid tz parameter"},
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
			wantTZ: "UTC",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			got, err := handlers.OptsFromRequest(req)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)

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
			assert.Equal(t, tc.wantTZ, got.Timeframe.Timezone.String())
		})
	}
}

func TestTimeframeFromRequest(t *testing.T) {
	useTestConfig(t)
	tests := []struct {
		name    string
		target  string
		want    db.Timeframe
		wantErr string
	}{
		{
			name:   "parses all fields",
			target: "/x?period=month&year=2023&month=4&week=14&from=10&to=20&tz=UTC",
			want: db.Timeframe{
				Period:   db.PeriodMonth,
				Year:     2023,
				Month:    4,
				Week:     14,
				FromUnix: 10,
				ToUnix:   20,
			},
		},
		{
			name:   "empty timeframe",
			target: "/x",
			want:   db.Timeframe{},
		},
		{name: "invalid period", target: "/x?period=quarter", wantErr: "invalid period parameter"},
		{name: "invalid year", target: "/x?year=abc", wantErr: "invalid year parameter"},
		{name: "zero year", target: "/x?year=0", wantErr: "invalid year parameter"},
		{name: "invalid month", target: "/x?month=1.5", wantErr: "invalid month parameter"},
		{name: "month zero", target: "/x?month=0", wantErr: "invalid month parameter"},
		{name: "month out of range", target: "/x?month=13", wantErr: "invalid month parameter"},
		{name: "invalid week", target: "/x?week=x", wantErr: "invalid week parameter"},
		{name: "week out of range", target: "/x?week=54", wantErr: "invalid week parameter"},
		{name: "invalid from", target: "/x?from=x", wantErr: "invalid from parameter"},
		{name: "invalid to", target: "/x?to=x", wantErr: "invalid to parameter"},
		{name: "invalid tz", target: "/x?tz=Not/A_Zone", wantErr: "invalid tz parameter"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			tf, err := handlers.TimeframeFromRequest(req)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, tf.Timezone)
			if tc.target == "/x" {
				assert.Equal(t, time.Now().Location().String(), tf.Timezone.String())
			}
			tf.Timezone = nil
			assert.Equal(t, tc.want, tf)
		})
	}
}

func TestTimeframeFromRequestTimezone(t *testing.T) {
	useTestConfig(t)
	localTZ := time.Now().Location().String()
	tzCases := []struct {
		name    string
		query   string
		cookie  string
		want    string
		wantErr string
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
		{name: "invalid query is rejected", query: "Not/A_Zone", wantErr: "invalid tz parameter"},
		{name: "empty query falls back to local", want: localTZ},
		{name: "cookie used when query missing", cookie: "Asia/Tokyo", want: "Asia/Tokyo"},
		{name: "cookie legacy override", cookie: "US/Pacific", want: "America/Los_Angeles"},
		{name: "invalid cookie falls back to local", cookie: "Not/A_Zone", want: localTZ},
		{name: "empty cookie falls back to local", cookie: "", want: localTZ},
		{name: "query wins over cookie", query: "Europe/Berlin", cookie: "Asia/Tokyo", want: "Europe/Berlin"},
		{name: "invalid query is rejected even with valid cookie", query: "Not/A_Zone", cookie: "Asia/Tokyo", wantErr: "invalid tz parameter"},
	}

	for _, tc := range tzCases {
		t.Run(tc.name, func(t *testing.T) {
			target := "/x"
			if tc.query != "" {
				target += "?tz=" + url.QueryEscape(tc.query)
			}
			req := httptest.NewRequest(http.MethodGet, target, nil)
			if tc.cookie != "" || tc.name == "empty cookie falls back to local" {
				req.AddCookie(&http.Cookie{Name: "tz", Value: tc.cookie})
			}

			tf, err := handlers.TimeframeFromRequest(req)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, tf.Timezone)
			assert.Equal(t, tc.want, tf.Timezone.String())
		})
	}
}
