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

func (s *Sqlite) ListAlbumMergeData(ctx context.Context, opts db.AlbumMergeDataOpts) (albums []*db.AlbumMergeData, err error) {
	albumIDs := uniqueInt32(opts.AlbumIDs)
	artistIDs := uniqueInt32(opts.ArtistIDs)
	if len(albumIDs) == 0 && len(artistIDs) == 0 {
		return nil, errors.New("ListAlbumMergeData: no scope provided")
	}

	var rows *sql.Rows
	if len(albumIDs) > 0 {
		query := `
			SELECT r.id, r.musicbrainz_id, r.image, rwt.title
			FROM releases r
			JOIN releases_with_title rwt ON rwt.id = r.id
			WHERE r.id IN (` + placeholders(len(albumIDs)) + `)
			ORDER BY r.id ASC`
		rows, err = s.conn(ctx).QueryContext(ctx, query, int32Args(albumIDs)...)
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
		return nil, fmt.Errorf("ListAlbumMergeData: albums: %w", err)
	}
	defer closeRows(&err, rows, "ListAlbumMergeData")

	for rows.Next() {
		var data db.AlbumMergeData
		var mbzID, image sql.NullString
		if err := rows.Scan(&data.ID, &mbzID, &image, &data.Title); err != nil {
			return nil, fmt.Errorf("ListAlbumMergeData: scan album: %w", err)
		}
		data.MusicBrainzID = parseNullableUUID(mbzID)
		data.Image = models.BuildImageList(parseNullableUUID(image))
		albums = append(albums, &data)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListAlbumMergeData: album rows: %w", err)
	}

	ids := make([]int32, 0, len(albums))
	for _, album := range albums {
		ids = append(ids, album.ID)
	}
	if len(ids) == 0 {
		return albums, nil
	}

	if err := s.fillAlbumMergeAliases(ctx, albums, ids); err != nil {
		return nil, err
	}

	artistsByAlbum, err := s.artistsForReleases(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("ListAlbumMergeData: artists: %w", err)
	}
	for _, album := range albums {
		album.Artists = artistsByAlbum[album.ID]
	}

	trackIDs, err := s.fillAlbumMergeTracks(ctx, albums, ids)
	if err != nil {
		return nil, err
	}
	if err := s.fillAlbumMergeTrackMetadata(ctx, albums, trackIDs); err != nil {
		return nil, err
	}

	return albums, nil
}

func (s *Sqlite) fillAlbumMergeAliases(ctx context.Context, albums []*db.AlbumMergeData, ids []int32) error {
	aliases, err := s.aliasesForEntities(ctx, "release_aliases", "release_id", ids)
	if err != nil {
		return fmt.Errorf("ListAlbumMergeData: album aliases: %w", err)
	}
	for _, album := range albums {
		for _, alias := range aliases[album.ID] {
			if alias.Primary {
				continue
			}
			album.Aliases = append(album.Aliases, alias.Alias)
		}
	}
	return nil
}

func (s *Sqlite) fillAlbumMergeTracks(ctx context.Context, albums []*db.AlbumMergeData, albumIDs []int32) (trackIDs []int32, err error) {
	query := `
		SELECT t.id, t.release_id, t.musicbrainz_id, t.duration, t.title
		FROM tracks_with_title t
		WHERE t.release_id IN (` + placeholders(len(albumIDs)) + `)
		ORDER BY t.release_id ASC, t.id ASC`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(albumIDs)...)
	if err != nil {
		return nil, fmt.Errorf("ListAlbumMergeData: tracks: %w", err)
	}
	defer closeRows(&err, rows, "ListAlbumMergeData")

	byID := make(map[int32]*db.AlbumMergeData, len(albums))
	for _, album := range albums {
		byID[album.ID] = album
	}
	for rows.Next() {
		var track db.AlbumMergeTrackData
		var albumID int32
		var mbzID sql.NullString
		if err := rows.Scan(&track.ID, &albumID, &mbzID, &track.Duration, &track.Title); err != nil {
			return nil, fmt.Errorf("ListAlbumMergeData: scan track: %w", err)
		}
		track.MusicBrainzID = parseNullableUUID(mbzID)
		album, ok := byID[albumID]
		if !ok {
			continue
		}
		album.Tracks = append(album.Tracks, track)
		trackIDs = append(trackIDs, track.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListAlbumMergeData: track rows: %w", err)
	}
	sort.Slice(trackIDs, func(i, j int) bool { return trackIDs[i] < trackIDs[j] })
	return trackIDs, nil
}

func (s *Sqlite) fillAlbumMergeTrackMetadata(ctx context.Context, albums []*db.AlbumMergeData, trackIDs []int32) error {
	if len(trackIDs) == 0 {
		return nil
	}
	trackByID := make(map[int32]*db.AlbumMergeTrackData, len(trackIDs))
	for _, album := range albums {
		for i := range album.Tracks {
			track := &album.Tracks[i]
			trackByID[track.ID] = track
		}
	}

	aliases, err := s.aliasesForEntities(ctx, "track_aliases", "track_id", trackIDs)
	if err != nil {
		return fmt.Errorf("ListAlbumMergeData: track aliases: %w", err)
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
		return fmt.Errorf("ListAlbumMergeData: track artists: %w", err)
	}
	for trackID, artists := range artistsByTrack {
		if track, ok := trackByID[trackID]; ok {
			track.Artists = artists
		}
	}

	return s.fillAlbumMergeTrackListens(ctx, trackIDs, trackByID)
}

func (s *Sqlite) fillAlbumMergeTrackListens(ctx context.Context, trackIDs []int32, trackByID map[int32]*db.AlbumMergeTrackData) (err error) {
	query := `
		SELECT track_id, listened_at
		FROM listens
		WHERE track_id IN (` + placeholders(len(trackIDs)) + `)
		ORDER BY track_id ASC, listened_at ASC`
	rows, err := s.conn(ctx).QueryContext(ctx, query, int32Args(trackIDs)...)
	if err != nil {
		return fmt.Errorf("ListAlbumMergeData: listens: %w", err)
	}
	defer closeRows(&err, rows, "ListAlbumMergeData")
	for rows.Next() {
		var trackID int32
		var listenedAt int64
		if err := rows.Scan(&trackID, &listenedAt); err != nil {
			return fmt.Errorf("ListAlbumMergeData: scan listen: %w", err)
		}
		if track, ok := trackByID[trackID]; ok {
			track.ListenTimes = append(track.ListenTimes, listenedAt)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("ListAlbumMergeData: listen rows: %w", err)
	}
	return nil
}
