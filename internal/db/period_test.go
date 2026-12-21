package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestPeriodUnset(t *testing.T) {
	var p db.Period
	require.True(t, p.IsZero())
	require.False(t, db.PeriodDay.IsZero())
}

func TestStartTimeFromPeriod(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name   string
		period db.Period
		want   time.Time
		zero   bool
	}{
		{name: "day", period: db.PeriodDay, want: now.AddDate(0, 0, -1)},
		{name: "week", period: db.PeriodWeek, want: now.AddDate(0, 0, -7)},
		{name: "month", period: db.PeriodMonth, want: now.AddDate(0, -1, 0)},
		{name: "year", period: db.PeriodYear, want: now.AddDate(-1, 0, 0)},
		{name: "all time", period: db.PeriodAllTime, zero: true},
		{name: "unknown defaults to day", period: db.Period("hour"), want: now.AddDate(0, 0, -1)},
		{name: "empty defaults to day", period: db.Period(""), want: now.AddDate(0, 0, -1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := db.StartTimeFromPeriod(tt.period)
			if tt.zero {
				assert.True(t, got.IsZero())
				return
			}
			assert.WithinDuration(t, tt.want, got, 2*time.Second)
		})
	}
}

func TestListenActivityOptsToTimes(t *testing.T) {
	lastMoment := func(year int, month time.Month, loc *time.Location) time.Time {
		return time.Date(year, month+1, 1, 0, 0, 0, 0, loc).Add(-time.Nanosecond)
	}

	t.Run("calendar year and month", func(t *testing.T) {
		tests := []struct {
			name      string
			opts      db.ListenActivityOpts
			wantStart time.Time
			wantEnd   time.Time
		}{
			{
				name:      "year",
				opts:      db.ListenActivityOpts{Year: 2024, Timezone: time.UTC},
				wantStart: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				wantEnd:   time.Date(2024, 12, 31, 23, 59, 59, 999999999, time.UTC),
			},
			{
				name:      "month",
				opts:      db.ListenActivityOpts{Year: 2024, Month: 2, Timezone: time.UTC},
				wantStart: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
				wantEnd:   lastMoment(2024, time.February, time.UTC),
			},
			{
				name:      "month in timezone",
				opts:      db.ListenActivityOpts{Year: 2024, Month: 6, Timezone: time.FixedZone("UTC+2", 2*3600)},
				wantStart: time.Date(2024, 6, 1, 0, 0, 0, 0, time.FixedZone("UTC+2", 2*3600)),
				wantEnd:   lastMoment(2024, time.June, time.FixedZone("UTC+2", 2*3600)),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				start, end := db.ListenActivityOptsToTimes(tt.opts)
				assert.True(t, start.Equal(tt.wantStart), "start = %s, want %s", start, tt.wantStart)
				assert.True(t, end.Equal(tt.wantEnd), "end = %s, want %s", end, tt.wantEnd)
				assert.Equal(t, tt.opts.Timezone, start.Location())
				assert.Equal(t, tt.opts.Timezone, end.Location())
			})
		}
	})

	t.Run("relative steps", func(t *testing.T) {
		loc := time.FixedZone("UTC+3", 3*3600)
		now := time.Now().In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		firstOfYear := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
		sunday := time.Date(now.Year(), now.Month(), now.Day()-int(now.Weekday()), 0, 0, 0, 0, loc)

		tests := []struct {
			name      string
			opts      db.ListenActivityOpts
			wantStart time.Time
			wantEnd   time.Time
		}{
			{
				name:      "day",
				opts:      db.ListenActivityOpts{Step: db.StepDay, Range: 4, Timezone: loc},
				wantStart: today.AddDate(0, 0, -3),
				wantEnd:   today.AddDate(0, 0, 1).Add(-time.Nanosecond),
			},
			{
				name:      "default step uses day",
				opts:      db.ListenActivityOpts{Range: 1, Timezone: loc},
				wantStart: today,
				wantEnd:   today.AddDate(0, 0, 1).Add(-time.Nanosecond),
			},
			{
				name:      "week",
				opts:      db.ListenActivityOpts{Step: db.StepWeek, Range: 4, Timezone: loc},
				wantStart: sunday.AddDate(0, 0, -7*2),
				wantEnd:   sunday.AddDate(0, 0, 7).Add(-time.Nanosecond),
			},
			{
				name:      "month",
				opts:      db.ListenActivityOpts{Step: db.StepMonth, Range: 3, Timezone: loc},
				wantStart: firstOfMonth.AddDate(0, -2, 0),
				wantEnd:   firstOfMonth.AddDate(0, 1, 0).Add(-time.Nanosecond),
			},
			{
				name:      "year",
				opts:      db.ListenActivityOpts{Step: db.StepYear, Range: 2, Timezone: loc},
				wantStart: firstOfYear.AddDate(-1, 0, 0),
				wantEnd:   firstOfYear.AddDate(1, 0, 0).Add(-time.Nanosecond),
			},
			{
				name:      "nil timezone uses UTC",
				opts:      db.ListenActivityOpts{Step: db.StepDay, Range: 1},
				wantStart: time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC),
				wantEnd:   time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day()+1, 0, 0, 0, 0, time.UTC).Add(-time.Nanosecond),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				start, end := db.ListenActivityOptsToTimes(tt.opts)
				locWant := loc
				if tt.opts.Timezone == nil {
					locWant = time.UTC
				}
				assert.True(t, start.Equal(tt.wantStart), "start = %s, want %s", start, tt.wantStart)
				assert.True(t, end.Equal(tt.wantEnd), "end = %s, want %s", end, tt.wantEnd)
				assert.Equal(t, locWant, start.Location())
				assert.Equal(t, locWant, end.Location())
			})
		}
	})
}

func TestTimeframeToTimeRange(t *testing.T) {
	utc := time.UTC
	t.Run("explicit from and to", func(t *testing.T) {
		from := time.Date(2024, 3, 1, 10, 0, 0, 0, utc)
		to := time.Date(2024, 3, 2, 11, 30, 0, 0, utc)
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{From: from, To: to})
		assert.True(t, t1.Equal(from))
		assert.True(t, t2.Equal(to))
	})

	t.Run("explicit from without to uses now", func(t *testing.T) {
		from := time.Date(2024, 3, 1, 10, 0, 0, 0, utc)
		before := time.Now()
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{From: from})
		after := time.Now()
		assert.True(t, t1.Equal(from))
		assert.False(t, t2.Before(before))
		assert.False(t, t2.After(after))
	})

	t.Run("unix timestamps", func(t *testing.T) {
		loc := time.FixedZone("UTC-5", -5*3600)
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{FromUnix: 100, ToUnix: 200, Timezone: loc})
		assert.True(t, t1.Equal(time.Unix(100, 0)))
		assert.True(t, t2.Equal(time.Unix(200, 0)))
		assert.Equal(t, loc, t1.Location())
		assert.Equal(t, loc, t2.Location())

		fromOnly := db.Timeframe{FromUnix: 100}
		before := time.Now()
		t1, t2 = db.TimeframeToTimeRange(fromOnly)
		after := time.Now()
		assert.True(t, t1.Equal(time.Unix(100, 0)))
		assert.False(t, t2.Before(before))
		assert.False(t, t2.After(after))
	})

	t.Run("year", func(t *testing.T) {
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Year: 2024, Timezone: utc})
		assert.True(t, t1.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, utc)))
		assert.True(t, t2.Equal(time.Date(2024, 12, 31, 23, 59, 59, 0, utc)))
	})

	t.Run("month with year including leap february", func(t *testing.T) {
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Year: 2024, Month: 2, Timezone: utc})
		assert.True(t, t1.Equal(time.Date(2024, 2, 1, 0, 0, 0, 0, utc)))
		assert.True(t, t2.Equal(time.Date(2024, 2, 29, 23, 59, 59, 0, utc)))
	})

	t.Run("month without year", func(t *testing.T) {
		now := time.Now().UTC()
		month := int(now.Month())
		year := now.Year()
		if month < 12 {
			month++
		} else {
			month = 11
		}
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Month: month, Timezone: utc})
		wantStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, utc)
		assert.True(t, t1.Equal(wantStart), "start = %s, want %s", t1, wantStart)
		assert.True(t, t2.Equal(wantStart.AddDate(0, 1, 0).Add(-time.Second)))
	})

	t.Run("iso week with year", func(t *testing.T) {
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Year: 2024, Week: 1, Timezone: utc})
		assert.True(t, t1.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, utc)))
		assert.True(t, t2.Equal(time.Date(2024, 1, 7, 23, 59, 59, 0, utc)))

		t1, t2 = db.TimeframeToTimeRange(db.Timeframe{Year: 2024, Week: 52, Timezone: utc})
		assert.True(t, t1.Equal(time.Date(2024, 12, 23, 0, 0, 0, 0, utc)))
		assert.True(t, t2.Equal(time.Date(2024, 12, 29, 23, 59, 59, 0, utc)))
	})

	t.Run("week timezone boundary", func(t *testing.T) {
		loc := time.FixedZone("UTC+9", 9*3600)
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Year: 2024, Week: 1, Timezone: loc})
		assert.True(t, t1.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, loc)))
		assert.True(t, t2.Equal(time.Date(2024, 1, 7, 23, 59, 59, 0, loc)))
	})

	t.Run("period", func(t *testing.T) {
		before := time.Now()
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{Period: db.PeriodDay})
		after := time.Now()
		assert.False(t, t1.Before(before.AddDate(0, 0, -1).Add(-2*time.Second)))
		assert.False(t, t1.After(after.AddDate(0, 0, -1).Add(2*time.Second)))
		assert.False(t, t2.Before(before))
		assert.False(t, t2.After(after))

		t1, t2 = db.TimeframeToTimeRange(db.Timeframe{Period: db.PeriodAllTime})
		assert.True(t, t1.IsZero())
		assert.False(t, t2.IsZero())
	})

	t.Run("empty returns zero values", func(t *testing.T) {
		t1, t2 := db.TimeframeToTimeRange(db.Timeframe{})
		assert.True(t, t1.IsZero())
		assert.True(t, t2.IsZero())
	})
}
