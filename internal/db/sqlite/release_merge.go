package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

type releaseMergeOptions struct {
	PrimaryTitle string
	ReplaceImage bool
}

type validatedReleaseSelection struct {
	AlbumIDs      []int32
	TargetAlbumID int32
	PrimaryTitle  string
}

func (s *Sqlite) mergeReleaseImageTx(ctx context.Context, tx querier, table string, fromID, toID int32, replace bool) error {
	var fromImage, fromSource, toImage sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT image, image_source FROM `+table+` WHERE id = ?`, fromID).
		Scan(&fromImage, &fromSource); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fetch source image: %w", err)
	}
	if !fromImage.Valid {
		return nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT image FROM `+table+` WHERE id = ?`, toID).
		Scan(&toImage); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fetch target image: %w", err)
	}
	if !replace && toImage.Valid {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE `+table+` SET image = ?, image_source = ? WHERE id = ?`,
		fromImage, fromSource, toID); err != nil {
		return fmt.Errorf("update target image: %w", err)
	}
	return nil
}

func (s *Sqlite) MergeAlbums(ctx context.Context, fromId, toId int32, replaceImage bool) error {
	_, err := s.MergeAlbumsWithResult(ctx, fromId, toId, replaceImage)
	return err
}

func (s *Sqlite) MergeAlbumsWithResult(ctx context.Context, fromId, toId int32, replaceImage bool) (db.ReleaseMergeResult, error) {
	if fromId == toId {
		return db.ReleaseMergeResult{}, fmt.Errorf("%w: MergeAlbums: source and target albums must differ", db.ErrInvalidInput)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return db.ReleaseMergeResult{}, fmt.Errorf("MergeAlbums: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := s.mergeReleaseTx(ctx, tx, fromId, toId, releaseMergeOptions{ReplaceImage: replaceImage})
	if err != nil {
		return db.ReleaseMergeResult{}, fmt.Errorf("MergeAlbums: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return db.ReleaseMergeResult{}, fmt.Errorf("MergeAlbums: commit: %w", err)
	}
	return result, nil
}

func (s *Sqlite) mergeReleaseTx(ctx context.Context, tx transaction, sourceID, targetID int32, opts releaseMergeOptions) (db.ReleaseMergeResult, error) {
	result := db.ReleaseMergeResult{
		SourceAlbumID: sourceID,
		TargetAlbumID: targetID,
	}
	if sourceID == targetID {
		return result, fmt.Errorf("%w: source and target albums must differ", db.ErrInvalidInput)
	}
	if err := requireRow(ctx, tx, "releases", sourceID, "merge release: source"); err != nil {
		return result, err
	}
	if err := requireRow(ctx, tx, "releases", targetID, "merge release: target"); err != nil {
		return result, err
	}

	txCtx := withTx(ctx, tx)
	albums, err := s.ListAlbumMergeData(txCtx, db.AlbumMergeDataOpts{AlbumIDs: []int32{sourceID, targetID}})
	if err != nil {
		return result, fmt.Errorf("fetch release data: %w", err)
	}
	var sourceData, targetData *db.AlbumMergeData
	for _, album := range albums {
		switch album.ID {
		case sourceID:
			sourceData = album
		case targetID:
			targetData = album
		}
	}
	if sourceData == nil || targetData == nil {
		return result, fmt.Errorf("release data missing: %w", db.ErrNotFound)
	}

	primaryTitle := opts.PrimaryTitle
	if strings.TrimSpace(primaryTitle) == "" {
		primaryTitle = targetData.Title
	}
	plan := albummerge.PlanAlbumMerge(sourceData, targetData, primaryTitle)
	result.MatchedTracks = len(plan.MatchedTracks)
	result.MovedTracks = len(plan.UnmatchedSourceTracks)
	for _, warning := range plan.Warnings {
		result.Warnings = append(result.Warnings, string(warning.Code))
	}

	if nullableUUID(sourceData.MusicBrainzID).Valid {
		if !nullableUUID(targetData.MusicBrainzID).Valid {
			if _, err := tx.ExecContext(ctx,
				`UPDATE releases SET musicbrainz_id = NULL WHERE id = ?`, sourceID); err != nil {
				return result, fmt.Errorf("clear source mbid: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE releases SET musicbrainz_id = ? WHERE id = ?`,
				sourceData.MusicBrainzID.String(), targetID); err != nil {
				return result, fmt.Errorf("transfer release mbid: %w", err)
			}
			result.AlbumMBIDTransferred = true
		} else if *sourceData.MusicBrainzID != *targetData.MusicBrainzID {
			result.AlbumMBIDConflict = true
		}
	}

	if err := s.mergeReleaseImageTx(ctx, tx, "releases", sourceID, targetID, opts.ReplaceImage); err != nil {
		return result, fmt.Errorf("image: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO release_aliases (release_id, alias, source, is_primary)
		SELECT ?, alias, source, 0 FROM release_aliases WHERE release_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("copy release aliases: %w", err)
	}

	var currentPrimary string
	err = tx.QueryRowContext(ctx,
		`SELECT alias FROM release_aliases WHERE release_id = ? AND is_primary = 1 LIMIT 1`, targetID).
		Scan(&currentPrimary)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, fmt.Errorf("fetch primary title: %w", err)
	}
	if primaryTitle != "" && primaryTitle != currentPrimary {
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO release_aliases (release_id, alias, source, is_primary)
			VALUES (?,?, 'Canonical', 0)`, targetID, primaryTitle); err != nil {
			return result, fmt.Errorf("insert primary title: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE release_aliases SET is_primary = 0 WHERE release_id = ?`, targetID); err != nil {
			return result, fmt.Errorf("clear primary title: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE release_aliases SET is_primary = 1 WHERE release_id = ? AND alias = ?`,
			targetID, primaryTitle); err != nil {
			return result, fmt.Errorf("set primary title: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary)
		SELECT DISTINCT artist_id, ?, 0 FROM (
			SELECT artist_id FROM artist_releases WHERE release_id = ?
			UNION
			SELECT at2.artist_id FROM artist_tracks at2
			JOIN tracks t ON t.id = at2.track_id
			WHERE t.release_id = ?
		)`, targetID, sourceID, sourceID); err != nil {
		return result, fmt.Errorf("merge release artists: %w", err)
	}

	matched := append([]albummerge.MatchedTrack(nil), plan.MatchedTracks...)
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].SourceTrackID != matched[j].SourceTrackID {
			return matched[i].SourceTrackID < matched[j].SourceTrackID
		}
		return matched[i].TargetTrackID < matched[j].TargetTrackID
	})
	for _, pair := range matched {
		res, err := mergeMatchedTrackTx(ctx, tx, pair.SourceTrackID, pair.TargetTrackID)
		if err != nil {
			return result, fmt.Errorf("merge track %d -> %d: %w", pair.SourceTrackID, pair.TargetTrackID, err)
		}
		result.ListensTransferred += res.ListensTransferred
		result.ListenConflicts += res.ListenConflicts
		result.TrackMBIDTransferred += res.TrackMBIDTransferred
		result.TrackMBIDConflict += res.TrackMBIDConflict
	}

	unmatched := append([]albummerge.TrackPreview(nil), plan.UnmatchedSourceTracks...)
	sort.Slice(unmatched, func(i, j int) bool { return unmatched[i].ID < unmatched[j].ID })
	for _, track := range unmatched {
		res, err := tx.ExecContext(ctx,
			`UPDATE tracks SET release_id = ? WHERE id = ? AND release_id = ?`,
			targetID, track.ID, sourceID)
		if err != nil {
			return result, fmt.Errorf("move track %d: %w", track.ID, err)
		}
		if err := requireRowAffected(res, "merge release: move track"); err != nil {
			return result, err
		}
	}

	if err := createMergeRedirectsTx(ctx, tx, plan.Redirects); err != nil {
		return result, fmt.Errorf("create redirects: %w", err)
	}
	result.Redirects = len(plan.Redirects)

	var remaining int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tracks WHERE release_id = ?`, sourceID).Scan(&remaining); err != nil {
		return result, fmt.Errorf("check source tracks: %w", err)
	}
	if remaining != 0 {
		return result, fmt.Errorf("source album still has %d tracks: %w", remaining, db.ErrConflict)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM releases WHERE id = ?`, sourceID)
	if err != nil {
		return result, fmt.Errorf("delete source release: %w", err)
	}
	if err := requireRowAffected(res, "merge release: delete source"); err != nil {
		return result, err
	}
	return result, nil
}

func mergeMatchedTrackTx(ctx context.Context, tx querier, sourceID, targetID int32) (db.ReleaseMergeResult, error) {
	result := db.ReleaseMergeResult{
		SourceAlbumID: sourceID,
		TargetAlbumID: targetID,
	}
	var sourceMBID, targetMBID sql.NullString
	if err := tx.QueryRowContext(ctx,
		`SELECT musicbrainz_id FROM tracks WHERE id = ?`, sourceID).Scan(&sourceMBID); err != nil {
		return result, fmt.Errorf("fetch source track mbid: %w", err)
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT musicbrainz_id FROM tracks WHERE id = ?`, targetID).Scan(&targetMBID); err != nil {
		return result, fmt.Errorf("fetch target track mbid: %w", err)
	}
	if sourceMBID.Valid {
		if !targetMBID.Valid {
			if _, err := tx.ExecContext(ctx,
				`UPDATE tracks SET musicbrainz_id = NULL WHERE id = ?`, sourceID); err != nil {
				return result, fmt.Errorf("clear source track mbid: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE tracks SET musicbrainz_id = ? WHERE id = ?`, sourceMBID.String, targetID); err != nil {
				return result, fmt.Errorf("transfer track mbid: %w", err)
			}
			result.TrackMBIDTransferred = 1
		} else if sourceMBID.String != targetMBID.String {
			result.TrackMBIDConflict = 1
		}
	}

	var sourceListens, conflicts int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM listens WHERE track_id = ?`, sourceID).Scan(&sourceListens); err != nil {
		return result, fmt.Errorf("count source listens: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM listens s
		JOIN listens t ON t.listened_at = s.listened_at
		WHERE s.track_id = ? AND t.track_id = ?`, sourceID, targetID).Scan(&conflicts); err != nil {
		return result, fmt.Errorf("count conflicting listens: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO listens (track_id, listened_at, user_id, client)
		SELECT ?, listened_at, user_id, client FROM listens WHERE track_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("transfer listens: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM listens WHERE track_id = ?`, sourceID); err != nil {
		return result, fmt.Errorf("discard conflicted listens: %w", err)
	}
	result.ListensTransferred = sourceListens - conflicts
	result.ListenConflicts = conflicts

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO track_aliases (track_id, alias, source, is_primary)
		SELECT ?, alias, source, 0 FROM track_aliases WHERE track_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("copy track aliases: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO artist_tracks (artist_id, track_id, is_primary)
		SELECT artist_id, ?, 0 FROM artist_tracks WHERE track_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("merge track artists: %w", err)
	}
	if err := retargetTrackRedirects(ctx, tx, sourceID, targetID); err != nil {
		return result, fmt.Errorf("retarget redirects: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, sourceID)
	if err != nil {
		return result, fmt.Errorf("delete source track: %w", err)
	}
	if err := requireRowAffected(res, "merge release: delete source track"); err != nil {
		return result, err
	}
	return result, nil
}

func createMergeRedirectsTx(ctx context.Context, tx querier, redirects []albummerge.RedirectPreview) error {
	now := time.Now().Unix()
	for _, redirect := range redirects {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO track_redirects (
				source_artist, source_title, source_album,
				display_artist, display_title, display_album,
				target_track_id, origin, enabled, created_at
			) VALUES (?,?,?,?,?,?,?, 'merge', 1, ?)
			ON CONFLICT(source_artist, source_title, source_album) DO UPDATE SET
				display_artist = excluded.display_artist,
				display_title = excluded.display_title,
				display_album = excluded.display_album,
				target_track_id = excluded.target_track_id,
				origin = 'merge'`,
			utils.NormalizeName(redirect.SourceArtist),
			utils.NormalizeName(redirect.SourceTitle),
			utils.NormalizeName(redirect.SourceAlbum),
			strings.TrimSpace(redirect.DisplayArtist),
			strings.TrimSpace(redirect.DisplayTitle),
			strings.TrimSpace(redirect.DisplayAlbum),
			redirect.TargetTrackID,
			now); err != nil {
			return err
		}
	}
	return nil
}

func validateReleaseSelectionsShape(selections []db.AlbumMergeSelection) error {
	used := make(map[int32]struct{})
	for _, selection := range selections {
		if selection.TargetAlbumID <= 0 {
			return fmt.Errorf("%w: target album id must be positive", db.ErrInvalidInput)
		}
		if len(selection.AlbumIDs) < 2 {
			return fmt.Errorf("%w: release merge requires at least two albums", db.ErrInvalidInput)
		}
		seen := make(map[int32]struct{}, len(selection.AlbumIDs))
		hasTarget := false
		for _, id := range selection.AlbumIDs {
			if id <= 0 {
				return fmt.Errorf("%w: album id must be positive", db.ErrInvalidInput)
			}
			if _, ok := seen[id]; ok {
				return fmt.Errorf("%w: duplicate album in release merge selection", db.ErrInvalidInput)
			}
			seen[id] = struct{}{}
			if _, ok := used[id]; ok {
				return fmt.Errorf("%w: album selected in multiple release merges", db.ErrInvalidInput)
			}
			used[id] = struct{}{}
			if id == selection.TargetAlbumID {
				hasTarget = true
			}
		}
		if !hasTarget {
			return fmt.Errorf("%w: target album must be part of release merge selection", db.ErrInvalidInput)
		}
	}
	return nil
}

func sortedAlbumIDs(ids []int32) []int32 {
	out := append([]int32(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func albumSelectionKey(ids []int32) string {
	sorted := sortedAlbumIDs(ids)
	parts := make([]string, 0, len(sorted))
	for _, id := range sorted {
		parts = append(parts, strconv.FormatInt(int64(id), 10))
	}
	return strings.Join(parts, ",")
}

func validateReleaseSelectionsAgainstPreview(selections []db.AlbumMergeSelection, preview albummerge.Preview) ([]validatedReleaseSelection, error) {
	components := make(map[string]albummerge.ComponentPreview, len(preview.Components))
	for _, component := range preview.Components {
		components[albumSelectionKey(component.AlbumIDs)] = component
	}
	pairs := make(map[string]albummerge.PairPreview, len(preview.Pairs))
	for _, pair := range preview.Pairs {
		pairs[albumSelectionKey([]int32{pair.SourceAlbumID, pair.TargetAlbumID})] = pair
	}
	out := make([]validatedReleaseSelection, 0, len(selections))
	for _, selection := range selections {
		ids := sortedAlbumIDs(selection.AlbumIDs)
		key := albumSelectionKey(ids)
		if len(ids) == 2 {
			pair, ok := pairs[key]
			if !ok {
				return nil, fmt.Errorf("%w: selected albums have no merge preview pair", db.ErrInvalidInput)
			}
			if pair.TargetAlbumID != selection.TargetAlbumID {
				return nil, fmt.Errorf("%w: release merge target does not match suggested target", db.ErrInvalidInput)
			}
			out = append(out, validatedReleaseSelection{
				AlbumIDs:      ids,
				TargetAlbumID: pair.TargetAlbumID,
				PrimaryTitle:  pair.PrimaryTitle,
			})
			continue
		}
		component, ok := components[key]
		if !ok {
			return nil, fmt.Errorf("%w: selected albums have no merge preview component", db.ErrInvalidInput)
		}
		if component.SuggestedTargetID != selection.TargetAlbumID {
			return nil, fmt.Errorf("%w: release merge target does not match suggested target", db.ErrInvalidInput)
		}
		out = append(out, validatedReleaseSelection{
			AlbumIDs:      ids,
			TargetAlbumID: component.SuggestedTargetID,
			PrimaryTitle:  component.PrimaryTitle,
		})
	}
	return out, nil
}

func (s *Sqlite) MergeArtists(ctx context.Context, fromId, toId int32, replaceImage, transferMbid bool) error {
	_, err := s.MergeArtistsWithAlbumMerges(ctx, fromId, toId, replaceImage, transferMbid, nil)
	return err
}

func (s *Sqlite) MergeArtistsWithAlbumMerges(ctx context.Context, fromId, toId int32, replaceImage, transferMbid bool, selections []db.AlbumMergeSelection) (db.ArtistMergeResult, error) {
	result := db.ArtistMergeResult{}
	if fromId == toId {
		return result, fmt.Errorf("%w: MergeArtists: source and target artists must differ", db.ErrInvalidInput)
	}
	if err := validateReleaseSelectionsShape(selections); err != nil {
		return result, fmt.Errorf("MergeArtists: %w", err)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return result, fmt.Errorf("MergeArtists: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "artists", fromId, "MergeArtists: source"); err != nil {
		return result, err
	}
	if err := requireRow(ctx, tx, "artists", toId, "MergeArtists: target"); err != nil {
		return result, err
	}
	txCtx := withTx(ctx, tx)

	if len(selections) > 0 {
		albums, err := s.ListAlbumMergeData(txCtx, db.AlbumMergeDataOpts{
			ArtistIDs: []int32{fromId, toId},
		})
		if err != nil {
			return result, fmt.Errorf("MergeArtists: fetch release data: %w", err)
		}
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: fromId,
			TargetArtistID: toId,
			Albums:         albums,
		})
		validated, err := validateReleaseSelectionsAgainstPreview(selections, preview)
		if err != nil {
			return result, fmt.Errorf("MergeArtists: %w", err)
		}
		for _, selection := range validated {
			for _, member := range selection.AlbumIDs {
				if member == selection.TargetAlbumID {
					continue
				}
				mergeResult, err := s.mergeReleaseTx(txCtx, tx, member, selection.TargetAlbumID, releaseMergeOptions{
					PrimaryTitle: selection.PrimaryTitle,
				})
				if err != nil {
					return result, fmt.Errorf("MergeArtists: merge albums %d -> %d: %w", member, selection.TargetAlbumID, err)
				}
				result.ReleaseMerges = append(result.ReleaseMerges, mergeResult)
				result.ListensTransferred += mergeResult.ListensTransferred
				result.ListenConflicts += mergeResult.ListenConflicts
			}
		}
	}

	if err := s.mergeReleaseImageTx(ctx, tx, "artists", fromId, toId, replaceImage); err != nil {
		return result, fmt.Errorf("MergeArtists: image: %w", err)
	}

	var mbidState artistMbidState
	if transferMbid {
		mbidState, err = readArtistMbidStateTx(ctx, tx, fromId)
		if err != nil {
			return result, fmt.Errorf("MergeArtists: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO artist_aliases (artist_id, alias, source, is_primary)
		SELECT ?, alias, source, 0 FROM artist_aliases WHERE artist_id = ?`, toId, fromId); err != nil {
		return result, fmt.Errorf("MergeArtists: copy aliases: %w", err)
	}
	if err := mergeArtistAssociationsTx(ctx, tx, "artist_tracks", "track_id", fromId, toId); err != nil {
		return result, fmt.Errorf("MergeArtists: tracks: %w", err)
	}
	if err := mergeArtistAssociationsTx(ctx, tx, "artist_releases", "release_id", fromId, toId); err != nil {
		return result, fmt.Errorf("MergeArtists: releases: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM artists WHERE id = ?`, fromId); err != nil {
		return result, fmt.Errorf("MergeArtists: delete source: %w", err)
	}
	if transferMbid {
		if err := applyArtistMbidStateTx(ctx, tx, toId, mbidState); err != nil {
			return result, fmt.Errorf("MergeArtists: transfer musicbrainz id: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("MergeArtists: commit: %w", err)
	}
	return result, nil
}
