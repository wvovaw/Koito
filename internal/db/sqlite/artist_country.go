package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

func (s *Sqlite) ArtistsPendingResolution(ctx context.Context, from int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, a.musicbrainz_id, awn.name, a.country, a.country_source,
			(SELECT COUNT(*) FROM listens l
			 JOIN artist_tracks at2 ON l.track_id = at2.track_id
			 WHERE at2.artist_id = a.id) AS listen_count
		FROM artists a
		JOIN artists_with_name awn ON awn.id = a.id
		WHERE a.resolution_status = 'pending' AND a.id > ?
		ORDER BY a.id ASC
		LIMIT 50`,
		from)
	if err != nil {
		return nil, fmt.Errorf("ArtistsPendingResolution: %w", err)
	}
	defer closeRows(&err, rows, "ArtistsPendingResolution")
	for rows.Next() {
		var a models.Artist
		var mbzID, country, countrySource sql.NullString
		if err := rows.Scan(&a.ID, &mbzID, &a.Name, &country, &countrySource, &a.ListenCount); err != nil {
			return nil, fmt.Errorf("ArtistsPendingResolution: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.ArtistCountry = models.ArtistCountry{
			Country: country.String,
			Source:  models.InformationSource(countrySource.String),
		}
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ArtistsPendingResolution: rows: %w", err)
	}
	return artists, nil
}

func (s *Sqlite) CountArtistsPendingResolution(ctx context.Context) (int64, error) {
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM artists
		WHERE resolution_status = 'pending'`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountArtistsPendingResolution: %w", err)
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
		  AND unicode_fold(awn.name) <> 'various artists'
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

func (s *Sqlite) queryPaginatedArtists(
	ctx context.Context,
	op string,
	query string,
	args []any,
	limit int,
	page int,
	scan func(*sql.Rows, *int64) (db.RankedItem[*models.Artist], error),
) (resp *db.PaginatedResponse[db.RankedItem[*models.Artist]], err error) {
	if limit == 0 {
		limit = defaultItemsPerPage
	}
	offset := (page - 1) * limit
	rows, err := s.conn(ctx).QueryContext(ctx, query, append(args, limit, offset)...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer closeRows(&err, rows, op)

	artists := make([]db.RankedItem[*models.Artist], 0, limit)
	var totalCount int64
	for rows.Next() {
		item, err := scan(rows, &totalCount)
		if err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		artists = append(artists, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows: %w", op, err)
	}
	return &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
		Items:        artists,
		TotalCount:   totalCount,
		ItemsPerPage: int32(limit),
		HasNextPage:  int64(offset+len(artists)) < totalCount,
		CurrentPage:  int32(page),
	}, nil
}

func (s *Sqlite) GetArtistsByCountryPaginated(ctx context.Context, opts db.GetArtistsByCountryOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	countryCond := "a.country = ?"
	args := []any{t1.Unix(), t2.Unix()}
	if opts.Country == db.ArtistCountryUnknown {
		countryCond = "a.country IS NULL"
	} else {
		args = append(args, opts.Country)
	}
	args = append(args, foldSearchText(opts.Query))

	query := `
		WITH ArtistCounts AS (
			SELECT at2.artist_id, COUNT(*) AS listen_count
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			JOIN artists a ON a.id = at2.artist_id
			JOIN artists_with_name awn ON awn.id = at2.artist_id
			WHERE l.listened_at BETWEEN ? AND ?
			  AND ` + countryCond + `
			  AND unicode_fold(awn.name) <> 'various artists'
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
			WHERE INSTR(unicode_fold(awn.name), ?) > 0
			ORDER BY r.rank, r.artist_id
			LIMIT ? OFFSET ?
		)
		SELECT f.artist_id, awn.name, a.musicbrainz_id, a.image, f.listen_count, f.rank, f.total_count
		FROM Filtered f
		JOIN artists a ON a.id = f.artist_id
		JOIN artists_with_name awn ON awn.id = f.artist_id
		ORDER BY f.rank, f.artist_id`

	return s.queryPaginatedArtists(ctx, "GetArtistsByCountryPaginated", query, args, opts.Limit, opts.Page,
		func(rows *sql.Rows, totalCount *int64) (db.RankedItem[*models.Artist], error) {
			var a models.Artist
			var mbzID, image sql.NullString
			var item db.RankedItem[*models.Artist]
			if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &a.ListenCount, &item.Rank, totalCount); err != nil {
				return item, err
			}
			a.MbzID = parseNullableUUID(mbzID)
			a.Image = models.BuildImageList(parseNullableUUID(image))
			item.Item = &a
			return item, nil
		})
}

func (s *Sqlite) GetUnresolvedArtistsPaginated(ctx context.Context, opts db.GetUnresolvedArtistsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error) {
	reason := string(opts.Reason)

	query := `
		WITH Unresolved AS (
			SELECT a.id AS artist_id,
			       awn.name AS name,
			       a.musicbrainz_id,
			       a.country,
			       a.resolution_status,
			       a.resolution_reason,
			       a.image,
			       (SELECT group_concat(aa.alias, '||')
			        FROM artist_aliases aa
			        WHERE aa.artist_id = a.id) AS aliases,
			       (SELECT COUNT(*) FROM listens l
			        JOIN artist_tracks at2 ON l.track_id = at2.track_id
			        WHERE at2.artist_id = a.id) AS listen_count
			FROM artists a
			JOIN artists_with_name awn ON awn.id = a.id
			WHERE unicode_fold(awn.name) <> 'various artists'
			  AND (a.resolution_status <> 'resolved' OR a.musicbrainz_id IS NULL OR a.country IS NULL)
		),
		Ranked AS (
			SELECT u.*, RANK() OVER (ORDER BY u.listen_count DESC) AS rank
			FROM Unresolved u
		),
		Filtered AS (
			SELECT r.*, COUNT(*) OVER () AS total_count
			FROM Ranked r
			WHERE INSTR(unicode_fold(r.name), ?) > 0
			  AND (? = '' OR r.resolution_reason = ?)
			ORDER BY r.listen_count DESC, r.artist_id ASC
			LIMIT ? OFFSET ?
		)
		SELECT artist_id, name, aliases, musicbrainz_id, country, resolution_status,
		       resolution_reason, image, listen_count, rank, total_count
		FROM Filtered
		ORDER BY listen_count DESC, artist_id ASC`

	args := []any{foldSearchText(opts.Query), reason, reason}
	return s.queryPaginatedArtists(ctx, "GetUnresolvedArtistsPaginated", query, args, opts.Limit, opts.Page,
		func(rows *sql.Rows, totalCount *int64) (db.RankedItem[*models.Artist], error) {
			var a models.Artist
			var mbzID, country, aliasesConcat, resolutionReason, image sql.NullString
			var resolutionStatus string
			var item db.RankedItem[*models.Artist]
			if err := rows.Scan(
				&a.ID,
				&a.Name,
				&aliasesConcat,
				&mbzID,
				&country,
				&resolutionStatus,
				&resolutionReason,
				&image,
				&a.ListenCount,
				&item.Rank,
				totalCount,
			); err != nil {
				return item, err
			}
			a.MbzID = parseNullableUUID(mbzID)
			a.Country = country.String
			a.Status = models.ArtistResolutionStatus(resolutionStatus)
			a.Reason = parseResolutionReason(resolutionReason)
			a.Image = models.BuildImageList(parseNullableUUID(image))
			a.Aliases = []string{}
			if aliasesConcat.Valid && aliasesConcat.String != "" {
				a.Aliases = strings.Split(aliasesConcat.String, "||")
				utils.Unique(&a.Aliases)
			}
			item.Item = &a
			return item, nil
		})
}
