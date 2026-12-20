package application

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestNormalizeToStep(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	input := time.Date(2024, time.January, 7, 23, 15, 0, 123, loc)

	tests := []struct {
		name string
		step db.StepInterval
		want time.Time
	}{
		{
			name: "day",
			step: db.StepDay,
			want: time.Date(2024, time.January, 7, 0, 0, 0, 0, loc),
		},
		{
			name: "week maps sunday to monday",
			step: db.StepWeek,
			want: time.Date(2024, time.January, 1, 0, 0, 0, 0, loc),
		},
		{
			name: "month",
			step: db.StepMonth,
			want: time.Date(2024, time.January, 1, 0, 0, 0, 0, loc),
		},
		{
			name: "year",
			step: db.StepYear,
			want: time.Date(2024, time.January, 1, 0, 0, 0, 0, loc),
		},
		{
			name: "unknown step is unchanged",
			step: db.StepInterval("bogus"),
			want: input,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, normalizeToStep(input, tc.step))
		})
	}
}

func TestAddStep(t *testing.T) {
	start := time.Date(2024, time.January, 15, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		step db.StepInterval
		want time.Time
	}{
		{name: "day", step: db.StepDay, want: time.Date(2024, time.January, 16, 0, 0, 0, 0, time.UTC)},
		{name: "week", step: db.StepWeek, want: time.Date(2024, time.January, 22, 0, 0, 0, 0, time.UTC)},
		{name: "month", step: db.StepMonth, want: time.Date(2024, time.February, 15, 0, 0, 0, 0, time.UTC)},
		{name: "year", step: db.StepYear, want: time.Date(2025, time.January, 15, 0, 0, 0, 0, time.UTC)},
		{name: "default falls back to day", step: db.StepInterval("bogus"), want: time.Date(2024, time.January, 16, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, addStep(start, tc.step))
		})
	}
}

func TestProcessActivityBuckets(t *testing.T) {
	utc := time.UTC

	t.Run("month step over a calendar year yields twelve buckets", func(t *testing.T) {
		items := []db.ListenActivityItem{
			{Start: time.Date(2024, time.March, 15, 12, 0, 0, 0, utc), Listens: 2},
			{Start: time.Date(2024, time.March, 31, 23, 59, 0, 0, utc), Listens: 3},
			{Start: time.Date(2024, time.December, 1, 0, 0, 0, 0, utc), Listens: 4},
		}
		got := processActivity(items, db.ListenActivityOpts{Step: db.StepMonth, Year: 2024, Timezone: utc})
		require.Len(t, got, 12)
		assert.Equal(t, time.Date(2024, time.January, 1, 0, 0, 0, 0, utc), got[0].Start)
		assert.Equal(t, int64(0), got[0].Listens)
		assert.Equal(t, time.Date(2024, time.March, 1, 0, 0, 0, 0, utc), got[2].Start)
		assert.Equal(t, int64(5), got[2].Listens)
		assert.Equal(t, time.Date(2024, time.December, 1, 0, 0, 0, 0, utc), got[11].Start)
		assert.Equal(t, int64(4), got[11].Listens)
	})

	t.Run("year step over a calendar year yields one bucket", func(t *testing.T) {
		items := []db.ListenActivityItem{
			{Start: time.Date(2024, time.March, 15, 12, 0, 0, 0, utc), Listens: 2},
			{Start: time.Date(2024, time.December, 1, 0, 0, 0, 0, utc), Listens: 4},
			{Start: time.Date(2023, time.December, 1, 0, 0, 0, 0, utc), Listens: 99},
		}
		got := processActivity(items, db.ListenActivityOpts{Step: db.StepYear, Year: 2024, Timezone: utc})
		require.Len(t, got, 1)
		assert.Equal(t, time.Date(2024, time.January, 1, 0, 0, 0, 0, utc), got[0].Start)
		assert.Equal(t, int64(6), got[0].Listens)
	})

	t.Run("day step preserves location", func(t *testing.T) {
		loc, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)
		opts := db.ListenActivityOpts{Step: db.StepDay, Year: 2024, Month: 6, Timezone: loc}
		items := []db.ListenActivityItem{
			{Start: time.Date(2024, time.June, 2, 10, 0, 0, 0, loc), Listens: 1},
		}
		got := processActivity(items, opts)
		require.Len(t, got, 30)
		assert.Equal(t, time.Date(2024, time.June, 1, 0, 0, 0, 0, loc), got[0].Start)
		assert.Equal(t, int64(1), got[1].Listens)
	})
}
