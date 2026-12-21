package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) CountListens(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM listens WHERE listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}

func (s *Sqlite) CountListensToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)
	var count int64
	var err error
	switch {
	case opts.ArtistID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COUNT(*) FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = ?`,
			t1.Unix(), t2.Unix(), opts.ArtistID).Scan(&count)
	case opts.AlbumID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COUNT(*) FROM listens l
			JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = ?`,
			t1.Unix(), t2.Unix(), opts.AlbumID).Scan(&count)
	case opts.TrackID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COUNT(*) FROM listens
			WHERE listened_at BETWEEN ? AND ? AND track_id = ?`,
			t1.Unix(), t2.Unix(), opts.TrackID).Scan(&count)
	default:
		return 0, errors.New("CountListensToItem: an id must be provided")
	}
	if err != nil {
		return 0, fmt.Errorf("CountListensToItem: %w", err)
	}
	return count, nil
}

func (s *Sqlite) CountTimeListened(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var seconds int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COALESCE(SUM(t.duration), 0)
		FROM listens l JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&seconds)
	return seconds, err
}

func (s *Sqlite) CountTimeListenedToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)
	var seconds int64
	var err error
	switch {
	case opts.ArtistID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COALESCE(SUM(t.duration), 0)
			FROM listens l JOIN tracks t ON l.track_id = t.id
			JOIN artist_tracks at2 ON t.id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = ?`,
			t1.Unix(), t2.Unix(), opts.ArtistID).Scan(&seconds)
	case opts.AlbumID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COALESCE(SUM(t.duration), 0)
			FROM listens l JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = ?`,
			t1.Unix(), t2.Unix(), opts.AlbumID).Scan(&seconds)
	case opts.TrackID > 0:
		err = s.conn(ctx).QueryRowContext(ctx, `
			SELECT COALESCE(SUM(t.duration), 0)
			FROM listens l JOIN tracks t ON l.track_id = t.id
			WHERE l.listened_at BETWEEN ? AND ? AND t.id = ?`,
			t1.Unix(), t2.Unix(), opts.TrackID).Scan(&seconds)
	default:
		return 0, errors.New("CountTimeListenedToItem: an id must be provided")
	}
	if err != nil {
		return 0, fmt.Errorf("CountTimeListenedToItem: %w", err)
	}
	return seconds, nil
}

func scanItemStats(rows *sql.Rows, op string) (stats map[int32]db.ItemStats, err error) {
	defer closeRows(&err, rows, op)
	stats = make(map[int32]db.ItemStats)
	for rows.Next() {
		var id int32
		var item db.ItemStats
		if err := rows.Scan(&id, &item.ListenCount, &item.TimeListened); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		stats[id] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows: %w", op, err)
	}
	return stats, nil
}

func (s *Sqlite) GetArtistStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	if len(ids) == 0 {
		return map[int32]db.ItemStats{}, nil
	}
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	query := fmt.Sprintf(`
		SELECT at2.artist_id, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON l.track_id = t.id
		JOIN artist_tracks at2 ON t.id = at2.track_id
		WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id IN (%s)
		GROUP BY at2.artist_id`, placeholders(len(ids)))
	args := append([]any{t1.Unix(), t2.Unix()}, int32Args(ids)...)
	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("GetArtistStats: %w", err)
	}
	return scanItemStats(rows, "GetArtistStats")
}

func (s *Sqlite) GetAlbumStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	if len(ids) == 0 {
		return map[int32]db.ItemStats{}, nil
	}
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	query := fmt.Sprintf(`
		SELECT t.release_id, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ? AND t.release_id IN (%s)
		GROUP BY t.release_id`, placeholders(len(ids)))
	args := append([]any{t1.Unix(), t2.Unix()}, int32Args(ids)...)
	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("GetAlbumStats: %w", err)
	}
	return scanItemStats(rows, "GetAlbumStats")
}

func (s *Sqlite) GetTrackStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	if len(ids) == 0 {
		return map[int32]db.ItemStats{}, nil
	}
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	query := fmt.Sprintf(`
		SELECT l.track_id, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ? AND l.track_id IN (%s)
		GROUP BY l.track_id`, placeholders(len(ids)))
	args := append([]any{t1.Unix(), t2.Unix()}, int32Args(ids)...)
	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("GetTrackStats: %w", err)
	}
	return scanItemStats(rows, "GetTrackStats")
}
