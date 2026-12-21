package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/db"
)

const (
	distinctArtistCountQuery = `
		SELECT COUNT(DISTINCT at2.artist_id)
		FROM listens l JOIN artist_tracks at2 ON l.track_id = at2.track_id
		WHERE l.listened_at BETWEEN ? AND ?`
	newArtistCountQuery = `
		SELECT COUNT(*) FROM (
			SELECT at2.artist_id
			FROM listens l JOIN artist_tracks at2 ON l.track_id = at2.track_id
			GROUP BY at2.artist_id
			HAVING MIN(l.listened_at) BETWEEN ? AND ?
		)`
	distinctAlbumCountQuery = `
		SELECT COUNT(DISTINCT t.release_id)
		FROM listens l JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ?`
	newAlbumCountQuery = `
		SELECT COUNT(*) FROM (
			SELECT t.release_id FROM listens l JOIN tracks t ON l.track_id = t.id
			GROUP BY t.release_id
			HAVING MIN(l.listened_at) BETWEEN ? AND ?
		)`
	distinctTrackCountQuery = `SELECT COUNT(DISTINCT track_id) FROM listens WHERE listened_at BETWEEN ? AND ?`
	newTrackCountQuery      = `
		SELECT COUNT(*) FROM (
			SELECT track_id FROM listens
			GROUP BY track_id
			HAVING MIN(listened_at) BETWEEN ? AND ?
		)`
)

func (s *Sqlite) queryTimeframeInt64(ctx context.Context, timeframe db.Timeframe, query string) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var value int64
	err := s.conn(ctx).QueryRowContext(ctx, query, t1.Unix(), t2.Unix()).Scan(&value)
	return value, err
}

func (s *Sqlite) CountListens(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe,
		`SELECT COUNT(*) FROM listens WHERE listened_at BETWEEN ? AND ?`)
}

func (s *Sqlite) CountArtists(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, distinctArtistCountQuery)
}

func (s *Sqlite) CountNewArtists(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, newArtistCountQuery)
}

func (s *Sqlite) CountAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, distinctAlbumCountQuery)
}

func (s *Sqlite) CountNewAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, newAlbumCountQuery)
}

func (s *Sqlite) CountTracks(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, distinctTrackCountQuery)
}

func (s *Sqlite) CountNewTracks(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, newTrackCountQuery)
}

func (s *Sqlite) CountTimeListened(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	return s.queryTimeframeInt64(ctx, timeframe, `
		SELECT COALESCE(SUM(t.duration), 0)
		FROM listens l JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ?`)
}

func itemListenScope(opts db.TimeListenedOpts, op string) (join, where string, arg int32, err error) {
	switch {
	case opts.ArtistID > 0:
		return "JOIN tracks t ON l.track_id = t.id JOIN artist_tracks at2 ON t.id = at2.track_id",
			"at2.artist_id = ?", opts.ArtistID, nil
	case opts.AlbumID > 0:
		return "JOIN tracks t ON l.track_id = t.id", "t.release_id = ?", opts.AlbumID, nil
	case opts.TrackID > 0:
		return "JOIN tracks t ON l.track_id = t.id", "t.id = ?", opts.TrackID, nil
	default:
		return "", "", 0, fmt.Errorf("%s: an id must be provided", op)
	}
}

func (s *Sqlite) queryItemTimeframeInt64(
	ctx context.Context,
	opts db.TimeListenedOpts,
	op string,
	selectExpr string,
) (int64, error) {
	join, where, arg, err := itemListenScope(opts, op)
	if err != nil {
		return 0, err
	}
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)
	query := `SELECT ` + selectExpr + ` FROM listens l ` + join +
		` WHERE l.listened_at BETWEEN ? AND ? AND ` + where
	var value int64
	if err := s.conn(ctx).QueryRowContext(ctx, query, t1.Unix(), t2.Unix(), arg).Scan(&value); err != nil {
		return 0, fmt.Errorf("%s: %w", op, err)
	}
	return value, nil
}

func (s *Sqlite) CountListensToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	return s.queryItemTimeframeInt64(ctx, opts, "CountListensToItem", "COUNT(*)")
}

func (s *Sqlite) CountTimeListenedToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error) {
	return s.queryItemTimeframeInt64(ctx, opts, "CountTimeListenedToItem", "COALESCE(SUM(t.duration), 0)")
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

func (s *Sqlite) getItemStats(
	ctx context.Context,
	timeframe db.Timeframe,
	ids []int32,
	op string,
	idExpr string,
	join string,
) (map[int32]db.ItemStats, error) {
	if len(ids) == 0 {
		return map[int32]db.ItemStats{}, nil
	}
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	query := fmt.Sprintf(`
		SELECT %s, COUNT(*), COALESCE(SUM(t.duration), 0)
		FROM listens l
		JOIN tracks t ON l.track_id = t.id
		%s
		WHERE l.listened_at BETWEEN ? AND ? AND %s IN (%s)
		GROUP BY %s`, idExpr, join, idExpr, placeholders(len(ids)), idExpr)
	args := append([]any{t1.Unix(), t2.Unix()}, int32Args(ids)...)
	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return scanItemStats(rows, op)
}

func (s *Sqlite) GetArtistStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	return s.getItemStats(ctx, timeframe, ids, "GetArtistStats", "at2.artist_id",
		"JOIN artist_tracks at2 ON t.id = at2.track_id")
}

func (s *Sqlite) GetAlbumStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	return s.getItemStats(ctx, timeframe, ids, "GetAlbumStats", "t.release_id", "")
}

func (s *Sqlite) GetTrackStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error) {
	return s.getItemStats(ctx, timeframe, ids, "GetTrackStats", "l.track_id", "")
}
