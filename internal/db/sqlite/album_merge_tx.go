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

type albumMergeTxOptions struct {
	PrimaryTitle     string
	ReplaceImage     bool
	FillMissingImage bool
	Mode             albummerge.Mode
	SourceArtistID   int32
	TargetArtistID   int32
}

type validatedAlbumSelection struct {
	AlbumIDs      []int32
	TargetAlbumID int32
	PrimaryTitle  string
}

type matchedTrackMergeResult struct {
	ListensTransferred   int64
	ListenConflicts      int64
	TrackMBIDTransferred int
	TrackMBIDConflict    int
}

func mergeEntityImageTx(ctx context.Context, tx querier, table string, fromID, toID int32, replace, fillMissing bool) error {
	if !replace && !fillMissing {
		return nil
	}
	var fromImage, fromSource, toImage sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT image, image_source FROM `+table+` WHERE id = ?`, fromID).
		Scan(&fromImage, &fromSource); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fetch source image: %w", err)
	}
	if !fromImage.Valid {
		return nil
	}
	if !replace {
		if err := tx.QueryRowContext(ctx, `SELECT image FROM `+table+` WHERE id = ?`, toID).
			Scan(&toImage); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("fetch target image: %w", err)
		}
		if toImage.Valid {
			return nil
		}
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

func (s *Sqlite) MergeAlbumsWithResult(ctx context.Context, fromId, toId int32, replaceImage bool) (db.AlbumMergeResult, error) {
	if fromId == toId {
		return db.AlbumMergeResult{}, fmt.Errorf("%w: MergeAlbums: source and target albums must differ", db.ErrInvalidInput)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return db.AlbumMergeResult{}, fmt.Errorf("MergeAlbums: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := s.mergeAlbumTx(ctx, tx, fromId, toId, albumMergeTxOptions{ReplaceImage: replaceImage})
	if err != nil {
		return db.AlbumMergeResult{}, fmt.Errorf("MergeAlbums: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return db.AlbumMergeResult{}, fmt.Errorf("MergeAlbums: commit: %w", err)
	}
	return result, nil
}

func (s *Sqlite) mergeAlbumTx(ctx context.Context, tx transaction, sourceID, targetID int32, opts albumMergeTxOptions) (db.AlbumMergeResult, error) {
	result := db.AlbumMergeResult{
		SourceAlbumID: sourceID,
		TargetAlbumID: targetID,
	}
	if sourceID == targetID {
		return result, fmt.Errorf("%w: source and target albums must differ", db.ErrInvalidInput)
	}
	if err := requireRow(ctx, tx, "releases", sourceID, "merge album: source"); err != nil {
		return result, err
	}
	if err := requireRow(ctx, tx, "releases", targetID, "merge album: target"); err != nil {
		return result, err
	}

	txCtx := withTx(ctx, tx)
	albums, err := s.ListAlbumMergeData(txCtx, db.AlbumMergeDataOpts{AlbumIDs: []int32{sourceID, targetID}})
	if err != nil {
		return result, fmt.Errorf("fetch album data: %w", err)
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
		return result, fmt.Errorf("album data missing: %w", db.ErrNotFound)
	}

	primaryTitle := opts.PrimaryTitle
	if strings.TrimSpace(primaryTitle) == "" {
		primaryTitle = targetData.Title
	}
	plan := albummerge.PlanAlbumMerge(sourceData, targetData, albummerge.MergePlanOptions{
		Mode:           opts.Mode,
		SourceArtistID: opts.SourceArtistID,
		TargetArtistID: opts.TargetArtistID,
		PrimaryTitle:   primaryTitle,
	})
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
				return result, fmt.Errorf("transfer album mbid: %w", err)
			}
			result.AlbumMBIDTransferred = true
		} else if *sourceData.MusicBrainzID != *targetData.MusicBrainzID {
			result.AlbumMBIDConflict = true
		}
	}

	if err := mergeEntityImageTx(ctx, tx, "releases", sourceID, targetID, opts.ReplaceImage, opts.FillMissingImage); err != nil {
		return result, fmt.Errorf("image: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO release_aliases (release_id, alias, source, is_primary)
		SELECT ?, alias, source, 0 FROM release_aliases WHERE release_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("copy album aliases: %w", err)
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

	targetHasPrimary, err := hasPrimaryAssociationTx(ctx, tx, "artist_releases", "release_id", targetID)
	if err != nil {
		return result, fmt.Errorf("check album primary artist: %w", err)
	}
	var promoteArtistID int32
	if !targetHasPrimary {
		promoteArtistID, err = sourcePrimaryAlbumArtistTx(ctx, tx, sourceID)
		if err != nil {
			return result, fmt.Errorf("fetch source primary artist: %w", err)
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
		return result, fmt.Errorf("merge album artists: %w", err)
	}
	if !targetHasPrimary && promoteArtistID != 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE artist_releases SET is_primary = 1 WHERE release_id = ? AND artist_id = ?`,
			targetID, promoteArtistID); err != nil {
			return result, fmt.Errorf("promote album primary artist: %w", err)
		}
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
		var listens int64
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM listens WHERE track_id = ?`, track.ID).Scan(&listens); err != nil {
			return result, fmt.Errorf("count moved track listens: %w", err)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE tracks SET release_id = ? WHERE id = ? AND release_id = ?`,
			targetID, track.ID, sourceID)
		if err != nil {
			return result, fmt.Errorf("move track %d: %w", track.ID, err)
		}
		if err := requireRowAffected(res, "merge album: move track"); err != nil {
			return result, err
		}
		result.ListensTransferred += listens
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
		return result, fmt.Errorf("delete source album: %w", err)
	}
	if err := requireRowAffected(res, "merge album: delete source"); err != nil {
		return result, err
	}
	return result, nil
}

func hasPrimaryAssociationTx(ctx context.Context, tx querier, table, refColumn string, id int32) (bool, error) {
	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE `+refColumn+` = ? AND is_primary = 1)`, id).
		Scan(&exists); err != nil {
		return false, err
	}
	return exists == 1, nil
}

func sourcePrimaryAlbumArtistTx(ctx context.Context, tx querier, releaseID int32) (int32, error) {
	var artistID int32
	err := tx.QueryRowContext(ctx,
		`SELECT artist_id FROM artist_releases WHERE release_id = ? ORDER BY is_primary DESC, artist_id ASC LIMIT 1`,
		releaseID).Scan(&artistID)
	if err == nil {
		return artistID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT at2.artist_id FROM artist_tracks at2
		JOIN tracks t ON t.id = at2.track_id
		WHERE t.release_id = ?
		ORDER BY at2.is_primary DESC, at2.artist_id ASC LIMIT 1`, releaseID).Scan(&artistID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return artistID, nil
}

func mergeMatchedTrackTx(ctx context.Context, tx querier, sourceID, targetID int32) (matchedTrackMergeResult, error) {
	result := matchedTrackMergeResult{}
	var sourceMBID, targetMBID sql.NullString
	var sourceDuration, targetDuration int32
	if err := tx.QueryRowContext(ctx,
		`SELECT musicbrainz_id, duration FROM tracks WHERE id = ?`, sourceID).
		Scan(&sourceMBID, &sourceDuration); err != nil {
		return result, fmt.Errorf("fetch source track: %w", err)
	}
	if err := tx.QueryRowContext(ctx,
		`SELECT musicbrainz_id, duration FROM tracks WHERE id = ?`, targetID).
		Scan(&targetMBID, &targetDuration); err != nil {
		return result, fmt.Errorf("fetch target track: %w", err)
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
	if targetDuration == 0 && sourceDuration > 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE tracks SET duration = ? WHERE id = ?`, sourceDuration, targetID); err != nil {
			return result, fmt.Errorf("transfer track duration: %w", err)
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

	targetHasPrimary, err := hasPrimaryAssociationTx(ctx, tx, "artist_tracks", "track_id", targetID)
	if err != nil {
		return result, fmt.Errorf("check track primary artist: %w", err)
	}
	var promoteArtistID int32
	if !targetHasPrimary {
		err := tx.QueryRowContext(ctx,
			`SELECT artist_id FROM artist_tracks WHERE track_id = ? ORDER BY is_primary DESC, artist_id ASC LIMIT 1`,
			sourceID).Scan(&promoteArtistID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return result, fmt.Errorf("fetch source primary track artist: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO artist_tracks (artist_id, track_id, is_primary)
		SELECT artist_id, ?, 0 FROM artist_tracks WHERE track_id = ?`,
		targetID, sourceID); err != nil {
		return result, fmt.Errorf("merge track artists: %w", err)
	}
	if !targetHasPrimary && promoteArtistID != 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE artist_tracks SET is_primary = 1 WHERE track_id = ? AND artist_id = ?`,
			targetID, promoteArtistID); err != nil {
			return result, fmt.Errorf("promote track primary artist: %w", err)
		}
	}

	if err := retargetTrackRedirects(ctx, tx, sourceID, targetID); err != nil {
		return result, fmt.Errorf("retarget redirects: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, sourceID)
	if err != nil {
		return result, fmt.Errorf("delete source track: %w", err)
	}
	if err := requireRowAffected(res, "merge album: delete source track"); err != nil {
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

func validateAlbumMergeSelectionsAgainstPreview(selections []db.AlbumMergeSelection, preview albummerge.Preview) ([]validatedAlbumSelection, error) {
	components := make(map[string]albummerge.ComponentPreview, len(preview.Components))
	for _, component := range preview.Components {
		components[albumSelectionKey(component.AlbumIDs)] = component
	}
	pairs := make(map[string]albummerge.PairPreview, len(preview.Pairs))
	for _, pair := range preview.Pairs {
		pairs[albumSelectionKey([]int32{pair.SourceAlbumID, pair.TargetAlbumID})] = pair
	}
	out := make([]validatedAlbumSelection, 0, len(selections))
	for _, selection := range selections {
		ids := sortedAlbumIDs(selection.AlbumIDs)
		key := albumSelectionKey(ids)
		if len(ids) == 2 {
			pair, ok := pairs[key]
			if !ok {
				return nil, fmt.Errorf("%w: selected albums have no merge preview pair", db.ErrInvalidInput)
			}
			if pair.TargetAlbumID != selection.TargetAlbumID {
				return nil, fmt.Errorf("%w: album merge target does not match suggested target", db.ErrInvalidInput)
			}
			out = append(out, validatedAlbumSelection{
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
			return nil, fmt.Errorf("%w: album merge target does not match suggested target", db.ErrInvalidInput)
		}
		out = append(out, validatedAlbumSelection{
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
	if err := db.ValidateAlbumMergeSelections(selections); err != nil {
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
			return result, fmt.Errorf("MergeArtists: fetch album data: %w", err)
		}
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: fromId,
			TargetArtistID: toId,
			Albums:         albums,
		})
		validated, err := validateAlbumMergeSelectionsAgainstPreview(selections, preview)
		if err != nil {
			return result, fmt.Errorf("MergeArtists: %w", err)
		}
		for _, selection := range validated {
			for _, member := range selection.AlbumIDs {
				if member == selection.TargetAlbumID {
					continue
				}
				mergeResult, err := s.mergeAlbumTx(txCtx, tx, member, selection.TargetAlbumID, albumMergeTxOptions{
					PrimaryTitle:     selection.PrimaryTitle,
					FillMissingImage: true,
					Mode:             albummerge.ModeArtistMerge,
					SourceArtistID:   fromId,
					TargetArtistID:   toId,
				})
				if err != nil {
					return result, fmt.Errorf("MergeArtists: merge albums %d -> %d: %w", member, selection.TargetAlbumID, err)
				}
				result.AlbumMerges = append(result.AlbumMerges, mergeResult)
				result.ListensTransferred += mergeResult.ListensTransferred
				result.ListenConflicts += mergeResult.ListenConflicts
			}
		}
	}

	if err := mergeEntityImageTx(ctx, tx, "artists", fromId, toId, replaceImage, false); err != nil {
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
