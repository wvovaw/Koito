package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

func (s *Sqlite) FindTrackRedirect(ctx context.Context, opts db.FindTrackRedirectOpts) (*models.TrackRedirect, error) {
	title := utils.NormalizeName(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("FindTrackRedirect: title missing: %w", db.ErrNotFound)
	}

	artistNames := make([]string, 0, len(opts.ArtistNames))
	seen := make(map[string]struct{}, len(opts.ArtistNames))
	for _, name := range opts.ArtistNames {
		norm := utils.NormalizeName(name)
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		artistNames = append(artistNames, norm)
	}

	query := `
		SELECT r.id, r.display_artist, r.display_title, r.display_album,
		       r.target_track_id, t.title, r.origin, r.enabled, r.created_at
		FROM track_redirects r
		JOIN tracks_with_title t ON t.id = r.target_track_id
		WHERE r.enabled = 1 AND r.source_title = ?`
	args := []any{title}

	if len(artistNames) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(artistNames)), ",")
		query += fmt.Sprintf(" AND (r.source_artist = '' OR r.source_artist IN (%s))", placeholders)
		for _, name := range artistNames {
			args = append(args, name)
		}
	} else {
		query += " AND r.source_artist = ''"
	}

	query += " AND (r.source_album = '' OR r.source_album = ?)"
	args = append(args, utils.NormalizeName(opts.Album))
	query += ` ORDER BY (r.source_album <> '') DESC, (r.source_artist <> '') DESC, r.id DESC LIMIT 1`

	redirect, err := scanTrackRedirect(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("FindTrackRedirect: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("FindTrackRedirect: %w", err)
	}
	return redirect, nil
}

func (s *Sqlite) SaveTrackRedirect(ctx context.Context, opts db.SaveTrackRedirectOpts) (*models.TrackRedirect, error) {
	if opts.TargetTrackID == 0 {
		return nil, errors.New("SaveTrackRedirect: target track id missing")
	}
	if strings.TrimSpace(opts.SourceTitle) == "" {
		return nil, errors.New("SaveTrackRedirect: source title missing")
	}

	sourceArtist := utils.NormalizeName(opts.SourceArtist)
	sourceTitle := utils.NormalizeName(opts.SourceTitle)
	sourceAlbum := utils.NormalizeName(opts.SourceAlbum)
	origin := opts.Origin
	if origin == "" {
		origin = "manual"
	}

	var targetTitle string
	err := s.db.QueryRowContext(ctx,
		`SELECT title FROM tracks_with_title WHERE id = ? LIMIT 1`, opts.TargetTrackID).
		Scan(&targetTitle)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("SaveTrackRedirect: target track: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("SaveTrackRedirect: target track: %w", err)
	}

	now := time.Now().Unix()
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO track_redirects (
			source_artist, source_title, source_album,
			display_artist, display_title, display_album,
			target_track_id, origin, enabled, created_at
		) VALUES (?,?,?,?,?,?,?,?,1,?)
		ON CONFLICT(source_artist, source_title, source_album) DO UPDATE SET
			display_artist = excluded.display_artist,
			display_title = excluded.display_title,
			display_album = excluded.display_album,
			target_track_id = excluded.target_track_id,
			origin = excluded.origin,
			enabled = 1`,
		sourceArtist, sourceTitle, sourceAlbum,
		strings.TrimSpace(opts.SourceArtist), strings.TrimSpace(opts.SourceTitle), strings.TrimSpace(opts.SourceAlbum),
		opts.TargetTrackID, origin, now,
	)
	if err != nil {
		return nil, fmt.Errorf("SaveTrackRedirect: upsert: %w", err)
	}

	redirect, err := scanTrackRedirect(s.db.QueryRowContext(ctx, `
		SELECT r.id, r.display_artist, r.display_title, r.display_album,
		       r.target_track_id, t.title, r.origin, r.enabled, r.created_at
		FROM track_redirects r
		JOIN tracks_with_title t ON t.id = r.target_track_id
		WHERE r.source_artist = ? AND r.source_title = ? AND r.source_album = ?`,
		sourceArtist, sourceTitle, sourceAlbum))
	if err != nil {
		return nil, fmt.Errorf("SaveTrackRedirect: read back: %w", err)
	}
	return redirect, nil
}

func (s *Sqlite) ListTrackRedirects(ctx context.Context) ([]*models.TrackRedirect, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.display_artist, r.display_title, r.display_album,
		       r.target_track_id, t.title, r.origin, r.enabled, r.created_at
		FROM track_redirects r
		JOIN tracks_with_title t ON t.id = r.target_track_id
		ORDER BY r.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("ListTrackRedirects: %w", err)
	}
	defer rows.Close()

	var redirects []*models.TrackRedirect
	for rows.Next() {
		redirect, err := scanTrackRedirect(rows)
		if err != nil {
			return nil, fmt.Errorf("ListTrackRedirects: scan: %w", err)
		}
		redirects = append(redirects, redirect)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListTrackRedirects: %w", err)
	}
	return redirects, nil
}

func (s *Sqlite) SetTrackRedirectEnabled(ctx context.Context, id int32, enabled bool) error {
	if id == 0 {
		return errors.New("SetTrackRedirectEnabled: id missing")
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE track_redirects SET enabled = ? WHERE id = ?`, boolToInt(enabled), id)
	if err != nil {
		return fmt.Errorf("SetTrackRedirectEnabled: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("SetTrackRedirectEnabled: rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("SetTrackRedirectEnabled: %w", db.ErrNotFound)
	}
	return nil
}

func (s *Sqlite) DeleteTrackRedirect(ctx context.Context, id int32) error {
	if id == 0 {
		return errors.New("DeleteTrackRedirect: id missing")
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM track_redirects WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("DeleteTrackRedirect: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("DeleteTrackRedirect: rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("DeleteTrackRedirect: %w", db.ErrNotFound)
	}
	return nil
}

// retargetTrackRedirects keeps existing rules valid when their target track is
// merged into another track. Rules that would collide with an existing source
// signature are dropped; the surviving rule already points at the new target.
func retargetTrackRedirects(ctx context.Context, tx *sql.Tx, fromId, toId int32) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE OR IGNORE track_redirects SET target_track_id = ? WHERE target_track_id = ?`,
		toId, fromId); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM track_redirects WHERE target_track_id = ?`, fromId); err != nil {
		return err
	}
	return nil
}

// createTrackRedirectsForMerge snapshots the source track's titles and artist
// names into redirects to the target. Album matching is deliberately left empty
// so a track merge also catches future scrobbles from a different release.
func createTrackRedirectsForMerge(ctx context.Context, tx *sql.Tx, fromId, toId int32) error {
	var targetExists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tracks WHERE id = ?`, toId).Scan(&targetExists); err != nil {
		return err
	}
	if targetExists == 0 {
		return fmt.Errorf("target track %d does not exist", toId)
	}

	titles, err := mergeSourceTitles(ctx, tx, fromId)
	if err != nil {
		return err
	}
	artists, err := mergeSourceArtists(ctx, tx, fromId)
	if err != nil {
		return err
	}
	if len(titles) == 0 {
		return nil
	}
	if len(artists) == 0 {
		artists = []string{""}
	}

	now := time.Now().Unix()
	for _, artist := range artists {
		for _, title := range titles {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO track_redirects (
					source_artist, source_title, source_album,
					display_artist, display_title, display_album,
					target_track_id, origin, enabled, created_at
				) VALUES (?,?, '', ?,?,'', ?, 'merge', 1, ?)
				ON CONFLICT(source_artist, source_title, source_album) DO UPDATE SET
					display_artist = excluded.display_artist,
					display_title = excluded.display_title,
					display_album = excluded.display_album,
					target_track_id = excluded.target_track_id,
					origin = 'merge',
					enabled = 1`,
				utils.NormalizeName(artist), utils.NormalizeName(title),
				strings.TrimSpace(artist), strings.TrimSpace(title),
				toId, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func mergeSourceTitles(ctx context.Context, tx *sql.Tx, trackId int32) ([]string, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT alias FROM track_aliases WHERE track_id = ? ORDER BY is_primary DESC, alias ASC`, trackId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var titles []string
	seen := make(map[string]struct{})
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		title = strings.TrimSpace(title)
		if title == "" {
			continue
		}
		key := utils.NormalizeName(title)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		titles = append(titles, title)
	}
	return titles, rows.Err()
}

func mergeSourceArtists(ctx context.Context, tx *sql.Tx, trackId int32) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT awn.name, at.is_primary
		FROM artist_tracks at
		JOIN artists_with_name awn ON awn.id = at.artist_id
		WHERE at.track_id = ?
		ORDER BY at.is_primary DESC, awn.name ASC`, trackId)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var artists []string
	seen := make(map[string]struct{})
	for rows.Next() {
		var artist string
		var isPrimary int
		if err := rows.Scan(&artist, &isPrimary); err != nil {
			return nil, err
		}
		_ = isPrimary
		artist = strings.TrimSpace(artist)
		if artist == "" {
			continue
		}
		key := utils.NormalizeName(artist)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		artists = append(artists, artist)
	}
	return artists, rows.Err()
}

type redirectScanner interface {
	Scan(dest ...any) error
}

func scanTrackRedirect(row redirectScanner) (*models.TrackRedirect, error) {
	var redirect models.TrackRedirect
	var enabled int
	var createdAt int64
	if err := row.Scan(
		&redirect.ID,
		&redirect.SourceArtist,
		&redirect.SourceTitle,
		&redirect.SourceAlbum,
		&redirect.TargetTrackID,
		&redirect.TargetTitle,
		&redirect.Origin,
		&enabled,
		&createdAt,
	); err != nil {
		return nil, err
	}
	redirect.Enabled = enabled == 1
	redirect.CreatedAt = time.Unix(createdAt, 0).UTC()
	return &redirect, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
