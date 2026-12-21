package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func (s *Sqlite) ArtistsWithoutCountry(ctx context.Context, from int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, a.musicbrainz_id, awn.name,
			(SELECT COUNT(*) FROM listens l
			 JOIN artist_tracks at2 ON l.track_id = at2.track_id
			 WHERE at2.artist_id = a.id) AS listen_count
		FROM artists a
		JOIN artists_with_name awn ON awn.id = a.id
		WHERE a.country_source IS NULL AND a.id > ?
		ORDER BY a.id ASC
		LIMIT 50`,
		from)
	if err != nil {
		return nil, fmt.Errorf("ArtistsWithoutCountry: %w", err)
	}
	defer closeRows(&err, rows, "ArtistsWithoutCountry")
	for rows.Next() {
		var a models.Artist
		var mbzID sql.NullString
		if err := rows.Scan(&a.ID, &mbzID, &a.Name, &a.ListenCount); err != nil {
			return nil, fmt.Errorf("ArtistsWithoutCountry: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ArtistsWithoutCountry: rows: %w", err)
	}
	return artists, nil
}

// CountArtistsPendingCountry считает артистов с MusicBrainz ID, чья страна ещё
// не определялась. Именно они стоят в очереди фоновой дозаправки.
func (s *Sqlite) CountArtistsPendingCountry(ctx context.Context) (int64, error) {
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM artists
		WHERE musicbrainz_id IS NOT NULL AND country_source IS NULL`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountArtistsPendingCountry: %w", err)
	}
	return count, nil
}

func (s *Sqlite) GetArtistCountryCounts(ctx context.Context, timeframe db.Timeframe) (counts []db.ArtistCountryCount, unknown int64, err error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.country, COUNT(DISTINCT at2.artist_id)
		FROM listens l
		JOIN artist_tracks at2 ON l.track_id = at2.track_id
		JOIN artists a ON a.id = at2.artist_id
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		WHERE l.listened_at BETWEEN ? AND ?
		  AND LOWER(awn.name) <> 'various artists'
		GROUP BY a.country
		ORDER BY COUNT(DISTINCT at2.artist_id) DESC, a.country ASC`,
		t1.Unix(), t2.Unix())
	if err != nil {
		return nil, 0, fmt.Errorf("GetArtistCountryCounts: %w", err)
	}
	defer closeRows(&err, rows, "GetArtistCountryCounts")

	counts = make([]db.ArtistCountryCount, 0)
	for rows.Next() {
		var country sql.NullString
		var count int64
		if err := rows.Scan(&country, &count); err != nil {
			return nil, 0, fmt.Errorf("GetArtistCountryCounts: scan: %w", err)
		}
		if !country.Valid {
			unknown = count
			continue
		}
		counts = append(counts, db.ArtistCountryCount{
			Country:     country.String,
			ArtistCount: count,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("GetArtistCountryCounts: rows: %w", err)
	}
	return counts, unknown, nil
}

func (s *Sqlite) GetArtistsByCountryPaginated(ctx context.Context, opts db.GetArtistsByCountryOpts) (resp *db.PaginatedResponse[db.RankedItem[*models.Artist]], err error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	countryCond := "a.country = ?"
	args := []any{t1.Unix(), t2.Unix()}
	if opts.Country == db.ArtistCountryUnknown {
		countryCond = "a.country IS NULL"
	} else {
		args = append(args, opts.Country)
	}
	args = append(args, opts.Query, opts.Query, opts.Limit, offset)

	query := `
		WITH ArtistCounts AS (
			SELECT at2.artist_id, COUNT(*) AS listen_count
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			JOIN artists a ON a.id = at2.artist_id
			JOIN artists_with_name awn ON awn.id = at2.artist_id
			WHERE l.listened_at BETWEEN ? AND ?
			  AND ` + countryCond + `
			  AND LOWER(awn.name) <> 'various artists'
			GROUP BY at2.artist_id
		),
		RankedArtists AS (
			SELECT artist_id, listen_count,
			       RANK() OVER (ORDER BY listen_count DESC) AS rank
			FROM ArtistCounts
		),
		Filtered AS (
			SELECT r.artist_id, r.listen_count, r.rank,
			       COUNT(*) OVER () AS total_count
			FROM RankedArtists r
			JOIN artists_with_name awn ON awn.id = r.artist_id
			WHERE (? = '' OR INSTR(LOWER(awn.name), LOWER(?)) > 0)
			ORDER BY r.rank, r.artist_id
			LIMIT ? OFFSET ?
		)
		SELECT f.artist_id, awn.name, a.musicbrainz_id, a.image, f.listen_count, f.rank, f.total_count
		FROM Filtered f
		JOIN artists a ON a.id = f.artist_id
		JOIN artists_with_name awn ON awn.id = f.artist_id
		ORDER BY f.rank, f.artist_id`

	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("GetArtistsByCountryPaginated: %w", err)
	}
	defer closeRows(&err, rows, "GetArtistsByCountryPaginated")

	artists := make([]db.RankedItem[*models.Artist], 0, opts.Limit)
	var totalCount int64
	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		var item db.RankedItem[*models.Artist]
		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &a.ListenCount, &item.Rank, &totalCount); err != nil {
			return nil, fmt.Errorf("GetArtistsByCountryPaginated: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		item.Item = &a
		artists = append(artists, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetArtistsByCountryPaginated: rows: %w", err)
	}
	return &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
		Items:        artists,
		TotalCount:   totalCount,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(artists)) < totalCount,
		CurrentPage:  int32(opts.Page),
	}, nil
}
