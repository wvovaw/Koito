package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func (s *Sqlite) ListReleaseDuplicates(ctx context.Context, opts db.ReleaseDuplicateOpts) (releases []*db.ReleaseDuplicateData, err error) {
	releaseIDs := uniqueInt32(opts.ReleaseIDs)
	artistIDs := uniqueInt32(opts.ArtistIDs)
	if len(releaseIDs) == 0 && len(artistIDs) == 0 {
		return nil, errors.New("ListReleaseDuplicates: no scope provided")
	}

	var rows *sql.Rows
	if len(releaseIDs) > 0 {
		query := `
			SELECT r.id, r.musicbrainz_id, r.image, rwt.title
			FROM releases r
			JOIN releases_with_title rwt ON rwt.id = r.id
			WHERE r.id IN (` + placeholders(len(releaseIDs)) + `)
			ORDER BY r.id ASC`
		rows, err = s.conn(ctx).QueryContext(ctx, query, int32Args(releaseIDs)...)
	} else {
		query := `
			SELECT DISTINCT r.id, r.musicbrainz_id, r.image, rwt.title
			FROM releases r
			JOIN releases_with_title rwt ON rwt.id = r.id
			JOIN artist_releases ar ON ar.release_id = r.id
			WHERE ar.artist_id IN (` + placeholders(len(artistIDs)) + `)
			ORDER BY r.id ASC`
		rows, err = s.conn(ctx).QueryContext(ctx, query, int32Args(artistIDs)...)
	}
	if err != nil {
		return nil, fmt.Errorf("ListReleaseDuplicates: releases: %w", err)
	}
	defer closeRows(&err, rows, "ListReleaseDuplicates")

	for rows.Next() {
		var data db.ReleaseDuplicateData
		var mbzID, image sql.NullString
		if err := rows.Scan(&data.ID, &mbzID, &image, &data.Title); err != nil {
			return nil, fmt.Errorf("ListReleaseDuplicates: scan release: %w", err)
		}
		data.MusicBrainzID = parseNullableUUID(mbzID)
		data.Image = models.BuildImageList(parseNullableUUID(image))
		releases = append(releases, &data)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListReleaseDuplicates: release rows: %w", err)
	}

	ids := make([]int32, 0, len(releases))
	for _, release := range releases {
		ids = append(ids, release.ID)
	}
	if len(ids) == 0 {
		return releases, nil
	}

	if err := s.fillDuplicateReleaseAliases(ctx, releases, ids); err != nil {
		return nil, err
	}

	artistsByRelease, err := s.artistsForReleases(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("ListReleaseDuplicates: artists: %w", err)
	}
	for _, release := range releases {
		release.Artists = artistsByRelease[release.ID]
	}

	trackIDs, err := s.fillDuplicateReleaseTracks(ctx, releases, ids)
	if err != nil {
		return nil, err
	}
	if err := s.fillDuplicateTrackMetadata(ctx, releases, trackIDs); err != nil {
		return nil, err
	}

	return releases, nil
}

func (s *Sqlite) fillDuplicateReleaseAliases(ctx context.Context, releases []*db.ReleaseDuplicateData, ids []int32) error {
	aliases, err := s.aliasesForEntities(ctx, "release_aliases", "release_id", ids)
	if err != nil {
		return fmt.Errorf("ListReleaseDuplicates: release aliases: %w", err)
	}
	for _, release := range releases {
		for _, alias := range aliases[release.ID] {
			if alias.Primary {
				continue
			}
			release.Aliases = append(release.Aliases, alias.Alias)
		}
	}
	return nil
}

func (s *Sqlite) fillDuplicateReleaseTracks(ctx context.Context, releases []*db.ReleaseDuplicateData, releaseIDs []int32) (trackIDs []int32, err error) {
	query := `
		SELECT t.id, t.release_id, t.musicbrainz_id, t.duration, t.title
		FROM tracks_with_title t
		WHERE t.release_id IN (` + placeholders(len(releaseIDs)) + `)
		ORDER BY t.release_id ASC, t.id ASC`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(releaseIDs)...)
	if err != nil {
		return nil, fmt.Errorf("ListReleaseDuplicates: tracks: %w", err)
	}
	defer closeRows(&err, rows, "ListReleaseDuplicates")

	byID := make(map[int32]*db.ReleaseDuplicateData, len(releases))
	for _, release := range releases {
		byID[release.ID] = release
	}
	for rows.Next() {
		var track db.ReleaseDuplicateTrackData
		var releaseID int32
		var mbzID sql.NullString
		if err := rows.Scan(&track.ID, &releaseID, &mbzID, &track.Duration, &track.Title); err != nil {
			return nil, fmt.Errorf("ListReleaseDuplicates: scan track: %w", err)
		}
		track.MusicBrainzID = parseNullableUUID(mbzID)
		release, ok := byID[releaseID]
		if !ok {
			continue
		}
		release.Tracks = append(release.Tracks, track)
		trackIDs = append(trackIDs, track.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListReleaseDuplicates: track rows: %w", err)
	}
	sort.Slice(trackIDs, func(i, j int) bool { return trackIDs[i] < trackIDs[j] })
	return trackIDs, nil
}

func (s *Sqlite) fillDuplicateTrackMetadata(ctx context.Context, releases []*db.ReleaseDuplicateData, trackIDs []int32) error {
	if len(trackIDs) == 0 {
		return nil
	}
	trackByID := make(map[int32]*db.ReleaseDuplicateTrackData, len(trackIDs))
	for _, release := range releases {
		for i := range release.Tracks {
			track := &release.Tracks[i]
			trackByID[track.ID] = track
		}
	}

	aliases, err := s.aliasesForEntities(ctx, "track_aliases", "track_id", trackIDs)
	if err != nil {
		return fmt.Errorf("ListReleaseDuplicates: track aliases: %w", err)
	}
	for trackID, list := range aliases {
		track, ok := trackByID[trackID]
		if !ok {
			continue
		}
		for _, alias := range list {
			if alias.Primary {
				continue
			}
			track.Aliases = append(track.Aliases, alias.Alias)
		}
	}

	artistsByTrack, err := s.artistsForTracks(ctx, trackIDs)
	if err != nil {
		return fmt.Errorf("ListReleaseDuplicates: track artists: %w", err)
	}
	for trackID, artists := range artistsByTrack {
		if track, ok := trackByID[trackID]; ok {
			track.Artists = artists
		}
	}

	if err := s.fillDuplicateTrackListens(ctx, trackIDs, trackByID); err != nil {
		return err
	}
	return nil
}

func (s *Sqlite) fillDuplicateTrackListens(ctx context.Context, trackIDs []int32, trackByID map[int32]*db.ReleaseDuplicateTrackData) (err error) {
	query := `
		SELECT track_id, listened_at
		FROM listens
		WHERE track_id IN (` + placeholders(len(trackIDs)) + `)
		ORDER BY track_id ASC, listened_at ASC`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(trackIDs)...)
	if err != nil {
		return fmt.Errorf("ListReleaseDuplicates: listens: %w", err)
	}
	defer closeRows(&err, rows, "ListReleaseDuplicates")
	for rows.Next() {
		var trackID int32
		var listenedAt int64
		if err := rows.Scan(&trackID, &listenedAt); err != nil {
			return fmt.Errorf("ListReleaseDuplicates: scan listen: %w", err)
		}
		if track, ok := trackByID[trackID]; ok {
			track.ListenTimes = append(track.ListenTimes, listenedAt)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("ListReleaseDuplicates: listen rows: %w", err)
	}
	return nil
}
