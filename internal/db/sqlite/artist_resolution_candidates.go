package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func nullableCandidateText(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func encodeCandidateAliases(aliases []string) (string, error) {
	if aliases == nil {
		aliases = []string{}
	}
	b, err := json.Marshal(aliases)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeCandidateAliases(raw sql.NullString) ([]string, error) {
	aliases := []string{}
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return aliases, nil
	}
	if err := json.Unmarshal([]byte(raw.String), &aliases); err != nil {
		return nil, err
	}
	if aliases == nil {
		aliases = []string{}
	}
	return aliases, nil
}

func updateArtistResolutionCandidatesTx(
	ctx context.Context,
	tx querier,
	artistID int32,
	update db.ResolutionCandidatesUpdate,
) error {
	if update.Clear {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM artist_resolution_candidates WHERE artist_id = ?`, artistID); err != nil {
			return fmt.Errorf("delete candidates: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE artists SET resolution_candidates_fetched_at = NULL WHERE id = ?`, artistID); err != nil {
			return fmt.Errorf("clear fetched_at: %w", err)
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM artist_resolution_candidates WHERE artist_id = ?`, artistID); err != nil {
		return fmt.Errorf("delete existing candidates: %w", err)
	}
	fetchedAt := update.FetchedAt.Unix()
	const insertQuery = `INSERT INTO artist_resolution_candidates (
		artist_id, position, mbid, name, disambiguation, country, area, type,
		gender, begin_date, end_date, ended, score, aliases_json, fetched_at
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
	for i, candidate := range update.Candidates {
		aliasesJSON, err := encodeCandidateAliases(candidate.Aliases)
		if err != nil {
			return fmt.Errorf("encode aliases: %w", err)
		}
		ended := 0
		if candidate.Ended {
			ended = 1
		}
		if _, err := tx.ExecContext(ctx, insertQuery,
			artistID,
			i,
			candidate.MbzID.String(),
			candidate.Name,
			nullableCandidateText(candidate.Disambiguation),
			nullableCandidateText(candidate.Country),
			nullableCandidateText(candidate.Area),
			nullableCandidateText(candidate.Type),
			nullableCandidateText(candidate.Gender),
			nullableCandidateText(candidate.BeginDate),
			nullableCandidateText(candidate.EndDate),
			ended,
			candidate.Score,
			aliasesJSON,
			fetchedAt,
		); err != nil {
			return wrapWriteError(err, "insert candidate")
		}
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE artists SET resolution_candidates_fetched_at = ? WHERE id = ?`, fetchedAt, artistID)
	if err != nil {
		return fmt.Errorf("set fetched_at: %w", err)
	}
	if err := requireRowAffected(res, "set fetched_at"); err != nil {
		return err
	}
	return nil
}

func (s *Sqlite) GetArtistResolutionCandidates(
	ctx context.Context,
	artistID int32,
) (candidates []models.ArtistResolutionCandidate, fetchedAt *time.Time, err error) {
	var fetched sql.NullInt64
	err = s.conn(ctx).QueryRowContext(ctx,
		`SELECT resolution_candidates_fetched_at FROM artists WHERE id = ?`, artistID).Scan(&fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: artist: %w", err)
	}
	if fetched.Valid {
		t := time.Unix(fetched.Int64, 0).UTC()
		fetchedAt = &t
	}
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT position, mbid, name, disambiguation, country, area, type, gender,
		       begin_date, end_date, ended, score, aliases_json
		FROM artist_resolution_candidates
		WHERE artist_id = ?
		ORDER BY position, mbid`,
		artistID)
	if err != nil {
		return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: %w", err)
	}
	defer closeRows(&err, rows, "GetArtistResolutionCandidates")
	candidates = []models.ArtistResolutionCandidate{}
	for rows.Next() {
		var c models.ArtistResolutionCandidate
		var mbid string
		var disambiguation, country, area, artistType, gender, beginDate, endDate, aliasesJSON sql.NullString
		var ended int
		if err := rows.Scan(
			&c.Position,
			&mbid,
			&c.Name,
			&disambiguation,
			&country,
			&area,
			&artistType,
			&gender,
			&beginDate,
			&endDate,
			&ended,
			&c.Score,
			&aliasesJSON,
		); err != nil {
			return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: scan: %w", err)
		}
		c.MbzID, err = uuid.Parse(mbid)
		if err != nil {
			return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: mbid %q: %w", mbid, err)
		}
		c.Disambiguation = disambiguation.String
		c.Country = country.String
		c.Area = area.String
		c.Type = artistType.String
		c.Gender = gender.String
		c.BeginDate = beginDate.String
		c.EndDate = endDate.String
		c.Ended = ended == 1
		c.Aliases, err = decodeCandidateAliases(aliasesJSON)
		if err != nil {
			return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: aliases: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("GetArtistResolutionCandidates: rows: %w", err)
	}
	return candidates, fetchedAt, nil
}

func (s *Sqlite) ArtistsMissingResolutionCandidates(ctx context.Context, from int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, a.musicbrainz_id, awn.name, a.country, a.country_source,
			(SELECT COUNT(*) FROM listens l
			 JOIN artist_tracks at2 ON l.track_id = at2.track_id
			 WHERE at2.artist_id = a.id) AS listen_count
		FROM artists a
		JOIN artists_with_name awn ON awn.id = a.id
		WHERE a.resolution_status = 'needs_review'
		  AND a.resolution_reason = 'ambiguous'
		  AND a.resolution_candidates_fetched_at IS NULL
		  AND a.id > ?
		ORDER BY a.id ASC
		LIMIT 50`,
		from)
	if err != nil {
		return nil, fmt.Errorf("ArtistsMissingResolutionCandidates: %w", err)
	}
	defer closeRows(&err, rows, "ArtistsMissingResolutionCandidates")
	for rows.Next() {
		var a models.Artist
		var mbzID, country, countrySource sql.NullString
		if err := rows.Scan(&a.ID, &mbzID, &a.Name, &country, &countrySource, &a.ListenCount); err != nil {
			return nil, fmt.Errorf("ArtistsMissingResolutionCandidates: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.ArtistCountry = models.ArtistCountry{
			Country: country.String,
			Source:  models.InformationSource(countrySource.String),
		}
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ArtistsMissingResolutionCandidates: rows: %w", err)
	}
	return artists, nil
}
