package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gabehf/koito/internal/db"
)

// GetExportPage returns only the rows owned by opts.UserID. Export is
// intentionally owner-scoped even though Koito is single-user; the other
// catalog/feed/stats reads are installation-wide.
func (s *Sqlite) GetExportPage(ctx context.Context, opts db.GetExportPageOpts) (items []*db.ExportItem, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT l.listened_at, l.user_id, l.client,
		       t.id AS track_id, t.musicbrainz_id AS track_mbid, t.duration,
		       t.release_id,
		       r.musicbrainz_id AS release_mbid, r.image, r.image_source, r.various_artists
		FROM listens l
		JOIN tracks t ON l.track_id = t.id
		JOIN releases r ON t.release_id = r.id
		WHERE l.user_id = ?
		  AND (l.listened_at > ? OR (l.listened_at = ? AND l.track_id > ?))
		ORDER BY l.listened_at, l.track_id
		LIMIT ?`,
		opts.UserID,
		opts.ListenedAt.Unix(), opts.ListenedAt.Unix(), opts.TrackID,
		opts.Limit,
	)
	if err != nil {
		return nil, fmt.Errorf("GetExportPage: %w", err)
	}
	defer closeRows(&err, rows, "GetExportPage")

	type exportRow struct {
		item            db.ExportItem
		listenedAt      int64
		client          sql.NullString
		trackMbid       sql.NullString
		releaseMbid     sql.NullString
		releaseImage    sql.NullString
		releaseImageSrc sql.NullString
		variousArtists  int
	}
	var raw []exportRow
	for rows.Next() {
		var r exportRow
		if err := rows.Scan(
			&r.listenedAt, &r.item.UserID, &r.client,
			&r.item.TrackID, &r.trackMbid, &r.item.TrackDuration,
			&r.item.ReleaseID,
			&r.releaseMbid, &r.releaseImage, &r.releaseImageSrc, &r.variousArtists,
		); err != nil {
			return nil, fmt.Errorf("GetExportPage: scan: %w", err)
		}
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetExportPage: rows: %w", err)
	}
	// Close before the batched alias/artist queries so a single-connection
	// pool cannot deadlock.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("GetExportPage: close rows: %w", err)
	}

	trackIDs := make([]int32, 0, len(raw))
	releaseIDs := make([]int32, 0, len(raw))
	for i := range raw {
		trackIDs = append(trackIDs, raw[i].item.TrackID)
		releaseIDs = append(releaseIDs, raw[i].item.ReleaseID)
	}
	trackAliasesByID, err := s.aliasesForEntities(ctx, "track_aliases", "track_id", trackIDs)
	if err != nil {
		return nil, fmt.Errorf("GetExportPage: track aliases: %w", err)
	}
	releaseAliasesByID, err := s.aliasesForEntities(ctx, "release_aliases", "release_id", releaseIDs)
	if err != nil {
		return nil, fmt.Errorf("GetExportPage: release aliases: %w", err)
	}
	artistsByTrack, err := s.artistsWithAliasesForTracks(ctx, trackIDs)
	if err != nil {
		return nil, fmt.Errorf("GetExportPage: artists: %w", err)
	}

	items = make([]*db.ExportItem, 0, len(raw))
	for i := range raw {
		r := &raw[i]
		item := r.item
		item.ListenedAt = time.Unix(r.listenedAt, 0).UTC()
		if r.client.Valid && r.client.String != "" {
			client := r.client.String
			item.Client = &client
		}
		item.TrackMbid = parseNullableUUID(r.trackMbid)
		item.ReleaseMbid = parseNullableUUID(r.releaseMbid)
		item.ReleaseImage = parseNullableUUID(r.releaseImage)
		item.ReleaseImageSource = r.releaseImageSrc.String
		item.VariousArtists = r.variousArtists == 1

		item.TrackAliases = trackAliasesByID[item.TrackID]
		item.ReleaseAliases = releaseAliasesByID[item.ReleaseID]
		item.Artists = artistsByTrack[item.TrackID]

		items = append(items, &item)
	}
	return items, nil
}
