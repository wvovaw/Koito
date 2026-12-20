package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

var (
	ErrListenActivity = errors.New("failed to retrieve listen activity")
	ErrListenStreak   = errors.New("failed to retrieve listen streak")
)

type ListenActivityResponse struct {
	Activity []db.ListenActivityItem `json:"activity"`
	Streak   int                     `json:"streak"`
}

func (s *AnalyticsService) GetListenActivity(ctx context.Context, opts db.ListenActivityOpts) (*ListenActivityResponse, error) {
	activity, err := s.Repository.GetListenActivity(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrListenActivity, err)
	}
	activity = processActivity(activity, opts)

	streak, err := s.Repository.GetListenStreak(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrListenStreak, err)
	}

	return &ListenActivityResponse{Activity: activity, Streak: streak}, nil
}

// ngl i hate this
func processActivity(
	items []db.ListenActivityItem,
	opts db.ListenActivityOpts,
) []db.ListenActivityItem {
	from, to := db.ListenActivityOptsToTimes(opts)

	buckets := make(map[string]int64)

	for _, item := range items {
		bucketStart := normalizeToStep(item.Start, opts.Step)
		key := bucketStart.Format("2006-01-02")
		buckets[key] += item.Listens
	}

	var result []db.ListenActivityItem

	for t := normalizeToStep(from, opts.Step); t.Before(to); t = addStep(t, opts.Step) {
		key := t.Format("2006-01-02")

		result = append(result, db.ListenActivityItem{
			Start:   t,
			Listens: buckets[key],
		})
	}

	return result
}

func normalizeToStep(t time.Time, step db.StepInterval) time.Time {
	switch step {
	case db.StepDay:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())

	case db.StepWeek:
		weekday := int(t.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := t.AddDate(0, 0, -(weekday - 1))
		return time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, t.Location())

	case db.StepMonth:
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())

	case db.StepYear:
		return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())

	default:
		return t
	}
}

func addStep(t time.Time, step db.StepInterval) time.Time {
	switch step {
	case db.StepDay:
		return t.AddDate(0, 0, 1)
	case db.StepWeek:
		return t.AddDate(0, 0, 7)
	case db.StepMonth:
		return t.AddDate(0, 1, 0)
	case db.StepYear:
		return t.AddDate(1, 0, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}
