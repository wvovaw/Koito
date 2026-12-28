package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

func (s *Sqlite) SwapTrackTitleArtist(ctx context.Context, opts db.SwapTrackTitleArtistOpts) error {
	if opts.ID == 0 {
		return errors.New("SwapTrackTitleArtist: track id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var releaseID int32
	if err := tx.QueryRowContext(ctx,
		`SELECT release_id FROM tracks WHERE id = ?`, opts.ID).Scan(&releaseID); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SwapTrackTitleArtist: track: %w", db.ErrNotFound)
	} else if err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: track: %w", err)
	}

	var oldTitle string
	if err := tx.QueryRowContext(ctx,
		`SELECT alias FROM track_aliases WHERE track_id = ? AND is_primary = 1 LIMIT 1`, opts.ID).Scan(&oldTitle); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SwapTrackTitleArtist: track has no primary title: %w", db.ErrInvalidInput)
	} else if err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: primary title: %w", err)
	}

	var oldArtistID int32
	var oldArtistName string
	if err := tx.QueryRowContext(ctx, `
		SELECT at.artist_id, awn.name
		FROM artist_tracks at
		JOIN artists_with_name awn ON awn.id = at.artist_id
		WHERE at.track_id = ? AND at.is_primary = 1
		ORDER BY at.artist_id ASC
		LIMIT 1`, opts.ID).Scan(&oldArtistID, &oldArtistName); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SwapTrackTitleArtist: track has no primary artist: %w", db.ErrInvalidInput)
	} else if err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: primary artist: %w", err)
	}

	oldTitle = strings.TrimSpace(oldTitle)
	oldArtistName = strings.TrimSpace(oldArtistName)
	if oldTitle == "" || oldArtistName == "" {
		return fmt.Errorf("SwapTrackTitleArtist: empty title or artist: %w", db.ErrInvalidInput)
	}
	if utils.NormalizeName(oldTitle) == utils.NormalizeName(oldArtistName) {
		return fmt.Errorf("SwapTrackTitleArtist: title and artist are the same: %w", db.ErrInvalidInput)
	}

	var newArtistID int32
	err = tx.QueryRowContext(ctx, `
		SELECT artist_id FROM artist_aliases
		WHERE alias = ? AND artist_id <> ?
		ORDER BY is_primary DESC, artist_id ASC
		LIMIT 1`, oldTitle, oldArtistID).Scan(&newArtistID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx,
			`INSERT INTO artists (resolution_status) VALUES ('pending')`)
		if err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: create artist: %w", err)
		}
		id64, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: new artist id: %w", err)
		}
		newArtistID = int32(id64)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (?, ?, 'Canonical', 1)`,
			newArtistID, oldTitle); err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: new artist alias: %w", err)
		}
	case err != nil:
		return fmt.Errorf("SwapTrackTitleArtist: find artist: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE track_aliases SET is_primary = 0 WHERE track_id = ?`, opts.ID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: clear track primary alias: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO track_aliases (track_id, alias, source, is_primary)
		VALUES (?, ?, 'Manual', 1)
		ON CONFLICT(track_id, alias) DO UPDATE SET is_primary = 1`,
		opts.ID, oldArtistName); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: set track primary alias: %w", err)
	}

	var oldReleaseIsPrimary int
	err = tx.QueryRowContext(ctx,
		`SELECT is_primary FROM artist_releases WHERE artist_id = ? AND release_id = ?`,
		oldArtistID, releaseID).Scan(&oldReleaseIsPrimary)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SwapTrackTitleArtist: old artist release: %w", err)
	}
	oldReleasePrimary := oldReleaseIsPrimary == 1

	if _, err := tx.ExecContext(ctx,
		`UPDATE artist_tracks SET is_primary = 0 WHERE track_id = ?`, opts.ID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: clear track artist primary: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO artist_tracks (artist_id, track_id, is_primary)
		VALUES (?, ?, 1)
		ON CONFLICT(artist_id, track_id) DO UPDATE SET is_primary = 1`,
		newArtistID, opts.ID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: set track artist: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM artist_tracks WHERE artist_id = ? AND track_id = ?`,
		oldArtistID, opts.ID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: remove old track artist: %w", err)
	}

	if oldReleasePrimary {
		if _, err := tx.ExecContext(ctx,
			`UPDATE artist_releases SET is_primary = 0 WHERE release_id = ?`, releaseID); err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: clear release primary artist: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO artist_releases (artist_id, release_id, is_primary)
			VALUES (?, ?, 1)
			ON CONFLICT(artist_id, release_id) DO UPDATE SET is_primary = 1`,
			newArtistID, releaseID); err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: set release primary artist: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary)
			VALUES (?, ?, 0)`, newArtistID, releaseID); err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: associate new artist to release: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM artist_releases
		WHERE artist_id = ? AND release_id = ?
		  AND NOT EXISTS (
			SELECT 1 FROM artist_tracks at
			JOIN tracks t ON t.id = at.track_id
			WHERE at.artist_id = ? AND t.release_id = ?
		  )`, oldArtistID, releaseID, oldArtistID, releaseID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: remove stale release association: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM artists
		WHERE id = ?
		  AND NOT EXISTS (SELECT 1 FROM artist_tracks WHERE artist_id = ?)`,
		oldArtistID, oldArtistID); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: remove orphaned artist: %w", err)
	}

	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO track_redirects (
			source_artist, source_title, source_album,
			display_artist, display_title, display_album,
			target_track_id, origin, enabled, created_at
		) VALUES (?, ?, '', ?, ?, '', ?, 'swap', 1, ?)
		ON CONFLICT(source_artist, source_title, source_album) DO UPDATE SET
			display_artist = excluded.display_artist,
			display_title = excluded.display_title,
			display_album = excluded.display_album,
			target_track_id = excluded.target_track_id,
			origin = excluded.origin`,
		utils.NormalizeName(oldArtistName), utils.NormalizeName(oldTitle),
		oldArtistName, oldTitle,
		opts.ID, now); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: redirect: %w", err)
	}

	if opts.ClearMBID {
		if _, err := tx.ExecContext(ctx,
			`UPDATE tracks SET musicbrainz_id = NULL WHERE id = ?`, opts.ID); err != nil {
			return fmt.Errorf("SwapTrackTitleArtist: clear musicbrainz id: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("SwapTrackTitleArtist: commit: %w", err)
	}
	return nil
}
