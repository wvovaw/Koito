package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func (s *Sqlite) GetTrack(ctx context.Context, opts db.GetTrackOpts) (*models.Track, error) {
	if opts.MusicBrainzID != uuid.Nil {
		var id int32
		err := s.conn(ctx).QueryRowContext(ctx,
			`SELECT id FROM tracks WHERE musicbrainz_id = ? LIMIT 1`, opts.MusicBrainzID.String()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetTrack: by MbzID: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetTrack: by MbzID: %w", err)
		}
		opts.ID = id
	} else if len(opts.ArtistIDs) > 0 && opts.ReleaseID != 0 {
		id, err := s.trackByTrackInfo(ctx, opts.Title, opts.ReleaseID, opts.ArtistIDs)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetTrack: by track info: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetTrack: by track info: %w", err)
		}
		opts.ID = id
	}

	return s.getTrackByID(ctx, opts.ID)
}

func (s *Sqlite) getTrackByID(ctx context.Context, id int32) (*models.Track, error) {
	var track models.Track
	var mbzID, image sql.NullString
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT t.id, t.musicbrainz_id, t.duration, t.release_id, t.title, r.image
		FROM tracks_with_title t
		JOIN releases r ON t.release_id = r.id
		WHERE t.id = ? LIMIT 1`, id).
		Scan(&track.ID, &mbzID, &track.Duration, &track.AlbumID, &track.Title, &image)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getTrackByID: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("getTrackByID: %w", err)
	}
	track.MbzID = parseNullableUUID(mbzID)
	track.Image = models.BuildImageList(parseNullableUUID(image))

	artists, err := s.artistsForTrack(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getTrackByID: artists: %w", err)
	}
	track.Artists = artists

	var listenCount int64
	if err := s.conn(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM listens WHERE track_id = ?`, id).Scan(&listenCount); err != nil {
		return nil, fmt.Errorf("getTrackByID: listen count: %w", err)
	}
	track.ListenCount = listenCount

	var timeListened int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COALESCE(SUM(t.duration), 0) FROM listens l JOIN tracks t ON l.track_id = t.id WHERE t.id = ?`,
		id).Scan(&timeListened); err != nil {
		return nil, fmt.Errorf("getTrackByID: time listened: %w", err)
	}
	track.TimeListened = timeListened

	var firstListenUnix int64
	err = s.conn(ctx).QueryRowContext(ctx,
		`SELECT listened_at FROM listens WHERE track_id = ? ORDER BY listened_at ASC LIMIT 1`, id).
		Scan(&firstListenUnix)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getTrackByID: first listen: %w", err)
	}
	track.FirstListen = firstListenUnix

	var rank int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT rank FROM (
			SELECT track_id, RANK() OVER (ORDER BY COUNT(*) DESC) AS rank
			FROM listens GROUP BY track_id
		) WHERE track_id = ?`, id).Scan(&rank); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getTrackByID: rank: %w", err)
	}
	track.AllTimeRank = rank

	return &track, nil
}

// trackByTrackInfo finds a track by title + release + all artist IDs. Mirrors GetTrackByTrackInfo.
func (s *Sqlite) trackByTrackInfo(ctx context.Context, title string, releaseID int32, artistIDs []int32) (int32, error) {
	if len(artistIDs) == 0 {
		return 0, errors.New("trackByTrackInfo: no artist IDs provided")
	}
	placeholders := strings.Repeat("?,", len(artistIDs))
	placeholders = placeholders[:len(placeholders)-1]
	query := fmt.Sprintf(`
		SELECT t.id FROM tracks_with_title t
		JOIN artist_tracks at2 ON at2.track_id = t.id
		WHERE t.title = ? AND t.release_id = ? AND at2.artist_id IN (%s)
		GROUP BY t.id
		HAVING COUNT(DISTINCT at2.artist_id) = ?`, placeholders)

	args := make([]any, 2+len(artistIDs)+1)
	args[0] = title
	args[1] = releaseID
	for i, id := range artistIDs {
		args[2+i] = id
	}
	args[2+len(artistIDs)] = len(artistIDs)

	var id int32
	return id, s.conn(ctx).QueryRowContext(ctx, query, args...).Scan(&id)
}

func (s *Sqlite) SaveTrack(ctx context.Context, opts db.SaveTrackOpts) (*models.Track, error) {
	if len(opts.ArtistIDs) < 1 {
		return nil, errors.New("SaveTrack: required parameter 'ArtistIDs' missing")
	}
	if slices.Contains(opts.ArtistIDs, 0) {
		return nil, errors.New("SaveTrack: none of 'ArtistIDs' may be 0")
	}
	if opts.AlbumID == 0 {
		return nil, errors.New("SaveTrack: required parameter 'AlbumID' missing")
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("SaveTrack: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO tracks (musicbrainz_id, release_id, duration) VALUES (?,?,?)`,
		nullableUUID(&opts.RecordingMbzID), opts.AlbumID, opts.Duration,
	)
	if err != nil {
		return nil, wrapWriteError(err, "SaveTrack: insert")
	}
	id64, _ := res.LastInsertId()
	id := int32(id64)

	for i, artistID := range opts.ArtistIDs {
		isPrimary := 0
		if i == 0 {
			isPrimary = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_tracks (artist_id, track_id, is_primary) VALUES (?,?,?)`,
			artistID, id, isPrimary); err != nil {
			return nil, fmt.Errorf("SaveTrack: associate artist to track: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,0)`,
			artistID, opts.AlbumID); err != nil {
			return nil, fmt.Errorf("SaveTrack: associate artist to release: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO track_aliases (track_id, alias, source, is_primary) VALUES (?,?,?,1)`,
		id, opts.Title, "Canonical"); err != nil {
		return nil, fmt.Errorf("SaveTrack: canonical alias: %w", err)
	}

	source := opts.AliasSource
	if source == "" {
		source = "MusicBrainz"
	}
	if len(opts.Aliases) > 0 {
		if err := insertAliasesTx(ctx, tx, "track_aliases", "track_id", id, opts.Aliases, source); err != nil {
			return nil, fmt.Errorf("SaveTrack: aliases: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("SaveTrack: commit: %w", err)
	}

	ret := &models.Track{
		ID:       id,
		Title:    opts.Title,
		Duration: opts.Duration,
		AlbumID:  opts.AlbumID,
	}
	if opts.RecordingMbzID != uuid.Nil {
		u := opts.RecordingMbzID
		ret.MbzID = &u
	}
	return ret, nil
}

func (s *Sqlite) SaveTrackAliases(ctx context.Context, id int32, aliases []string, source string) error {
	if id == 0 {
		return errors.New("SaveTrackAliases: track id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SaveTrackAliases: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "tracks", id, "SaveTrackAliases"); err != nil {
		return err
	}
	existing, err := collectAliasesTx(ctx, tx, "track_aliases", "track_id", id)
	if err != nil {
		return fmt.Errorf("SaveTrackAliases: fetch existing: %w", err)
	}
	aliases = append(aliases, existing...)

	if err := insertAliasesTx(ctx, tx, "track_aliases", "track_id", id, aliases, source); err != nil {
		return fmt.Errorf("SaveTrackAliases: %w", err)
	}
	return tx.Commit()
}

func (s *Sqlite) AddArtistsToTrack(ctx context.Context, opts db.AddArtistsToTrackOpts) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("AddArtistsToTrack: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, artistID := range opts.ArtistIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_tracks (artist_id, track_id, is_primary) VALUES (?,?,0)`,
			artistID, opts.TrackID); err != nil {
			return fmt.Errorf("AddArtistsToTrack: insert: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) UpdateTrack(ctx context.Context, opts db.UpdateTrackOpts) error {
	if opts.ID == 0 {
		return errors.New("UpdateTrack: track id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateTrack: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "tracks", opts.ID, "UpdateTrack"); err != nil {
		return err
	}
	if opts.MusicBrainzID != uuid.Nil {
		res, err := tx.ExecContext(ctx,
			`UPDATE tracks SET musicbrainz_id = ? WHERE id = ?`,
			opts.MusicBrainzID.String(), opts.ID)
		if err != nil {
			return wrapWriteError(err, "UpdateTrack: mbzid")
		}
		if err := requireRowAffected(res, "UpdateTrack: mbzid"); err != nil {
			return err
		}
	}
	if opts.Duration != 0 {
		res, err := tx.ExecContext(ctx,
			`UPDATE tracks SET duration = ? WHERE id = ?`,
			opts.Duration, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateTrack: duration: %w", err)
		}
		if err := requireRowAffected(res, "UpdateTrack: duration"); err != nil {
			return err
		}
	}
	if len(opts.AddArtists) > 0 {
		var releaseID int32
		err := tx.QueryRowContext(ctx, `SELECT release_id FROM tracks WHERE id = ?`, opts.ID).Scan(&releaseID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("UpdateTrack: fetch release: %w", db.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("UpdateTrack: fetch release: %w", err)
		}

		for _, artistID := range opts.AddArtists {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO artist_tracks (artist_id, track_id, is_primary) VALUES (?,?,0)`,
				artistID, opts.ID); err != nil {
				return fmt.Errorf("UpdateTrack: AssociateArtistToTrack: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,0)`,
				artistID, releaseID); err != nil {
				return fmt.Errorf("UpdateTrack: AssociateArtistToRelease: %w", err)
			}
		}
	}

	if len(opts.RemoveArtists) > 0 {
		for _, aid := range opts.RemoveArtists {
			if _, err = tx.ExecContext(ctx, `DELETE FROM artist_tracks
					WHERE artist_id = ?
					  AND track_id = ?
					  AND is_primary = false;`,
				aid, opts.ID,
			); err != nil {
				return fmt.Errorf("UpdateTrack: RemoveArtists: %w", err)
			}
		}
		if err = cleanOrphanedEntries(ctx, tx); err != nil {
			return fmt.Errorf("UpdateTrack: CleanOrphanedEntries: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) DeleteTrack(ctx context.Context, id int32) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("DeleteTrack: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `DELETE FROM tracks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("DeleteTrack: delete: %w", err)
	}
	if err := requireRowAffected(res, "DeleteTrack"); err != nil {
		return err
	}
	if err := cleanOrphanedEntries(ctx, tx); err != nil {
		return fmt.Errorf("DeleteTrack: clean: %w", err)
	}
	return tx.Commit()
}

func (s *Sqlite) DeleteTrackAlias(ctx context.Context, id int32, alias string) error {
	res, err := s.conn(ctx).ExecContext(ctx,
		`DELETE FROM track_aliases WHERE track_id = ? AND alias = ? AND is_primary = 0`,
		id, alias)
	if err != nil {
		return fmt.Errorf("DeleteTrackAlias: %w", err)
	}
	return requireRowAffected(res, "DeleteTrackAlias")
}

func (s *Sqlite) GetAllTrackAliases(ctx context.Context, id int32) (aliases []models.Alias, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx,
		`SELECT alias, source, is_primary FROM track_aliases WHERE track_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("GetAllTrackAliases: %w", err)
	}
	defer closeRows(&err, rows, "GetAllTrackAliases")
	for rows.Next() {
		var a models.Alias
		var isPrimary int
		if err := rows.Scan(&a.Alias, &a.Source, &isPrimary); err != nil {
			return nil, fmt.Errorf("GetAllTrackAliases: scan: %w", err)
		}
		a.ID = id
		a.Primary = isPrimary == 1
		aliases = append(aliases, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetAllTrackAliases: rows: %w", err)
	}
	return aliases, nil
}

func (s *Sqlite) SetPrimaryTrackAlias(ctx context.Context, id int32, alias string) error {
	if id == 0 {
		return errors.New("SetPrimaryTrackAlias: track id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SetPrimaryTrackAlias: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	primary, exists, err := findPrimaryAliasTx(ctx, tx, "track_aliases", "track_id", id, alias)
	if err != nil {
		return fmt.Errorf("SetPrimaryTrackAlias: fetch: %w", err)
	}
	if primary == alias {
		return nil
	}
	if !exists {
		return fmt.Errorf("SetPrimaryTrackAlias: alias does not exist: %w", db.ErrNotFound)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE track_aliases SET is_primary = 1 WHERE track_id = ? AND alias = ?`, id, alias); err != nil {
		return fmt.Errorf("SetPrimaryTrackAlias: set new: %w", err)
	}
	if primary != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE track_aliases SET is_primary = 0 WHERE track_id = ? AND alias = ?`, id, primary); err != nil {
			return fmt.Errorf("SetPrimaryTrackAlias: clear old: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) GetTracksWithNoDurationButHaveMbzID(ctx context.Context, from int32) (tracks []*models.Track, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT id, musicbrainz_id, duration, release_id, title
		FROM tracks_with_title
		WHERE duration = 0 AND musicbrainz_id IS NOT NULL AND id > ?
		ORDER BY id ASC LIMIT 20`,
		from)
	if err != nil {
		return nil, fmt.Errorf("GetTracksWithNoDurationButHaveMbzID: %w", err)
	}
	defer closeRows(&err, rows, "GetTracksWithNoDurationButHaveMbzID")
	for rows.Next() {
		var t models.Track
		var mbzID sql.NullString
		if err := rows.Scan(&t.ID, &mbzID, &t.Duration, &t.AlbumID, &t.Title); err != nil {
			return nil, fmt.Errorf("GetTracksWithNoDurationButHaveMbzID: scan: %w", err)
		}
		t.MbzID = parseNullableUUID(mbzID)
		tracks = append(tracks, &t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTracksWithNoDurationButHaveMbzID: rows: %w", err)
	}
	return tracks, nil
}

func (s *Sqlite) GetTopTracksPaginated(ctx context.Context, opts db.GetItemsOpts) (resp *db.PaginatedResponse[db.RankedItem[*models.Track]], err error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	var rows *sql.Rows

	switch {
	case opts.AlbumID > 0:
		query := `
			WITH TrackCounts AS (
				SELECT l.track_id, COUNT(*) AS listen_count
				FROM listens l
				JOIN tracks t ON l.track_id = t.id
				WHERE l.listened_at BETWEEN ? AND ? AND t.release_id = ?
				GROUP BY l.track_id
			),
			RankedTracks AS (
				SELECT track_id, listen_count,
					   RANK() OVER (ORDER BY listen_count DESC) AS rank,
					   COUNT(*) OVER () AS total_count
				FROM TrackCounts
				ORDER BY listen_count DESC, track_id
				LIMIT ? OFFSET ?
			)
			SELECT r.track_id, twt.title, twt.musicbrainz_id, twt.release_id, rls.image, r.listen_count, r.rank, r.total_count
			FROM RankedTracks r
			JOIN tracks_with_title twt ON twt.id = r.track_id
			JOIN releases rls ON twt.release_id = rls.id
			ORDER BY r.rank, r.track_id`

		rows, err = s.conn(ctx).QueryContext(ctx, query, t1.Unix(), t2.Unix(), opts.AlbumID, opts.Limit, offset)

	case opts.ArtistID > 0:
		query := `
			WITH TrackCounts AS (
				SELECT l.track_id, COUNT(*) AS listen_count
				FROM listens l
				JOIN artist_tracks at2 ON l.track_id = at2.track_id
				WHERE l.listened_at BETWEEN ? AND ? AND at2.artist_id = ?
				GROUP BY l.track_id
			),
			RankedTracks AS (
				SELECT track_id, listen_count,
					   RANK() OVER (ORDER BY listen_count DESC) AS rank,
					   COUNT(*) OVER () AS total_count
				FROM TrackCounts
				ORDER BY listen_count DESC, track_id
				LIMIT ? OFFSET ?
			)
			SELECT r.track_id, twt.title, twt.musicbrainz_id, twt.release_id, rls.image, r.listen_count, r.rank, r.total_count
			FROM RankedTracks r
			JOIN tracks_with_title twt ON twt.id = r.track_id
			JOIN releases rls ON twt.release_id = rls.id
			ORDER BY r.rank, r.track_id`

		rows, err = s.conn(ctx).QueryContext(ctx, query, t1.Unix(), t2.Unix(), opts.ArtistID, opts.Limit, offset)

	default:
		query := `
			WITH TrackCounts AS (
				SELECT track_id, COUNT(*) AS listen_count
				FROM listens
				WHERE listened_at BETWEEN ? AND ?
				GROUP BY track_id
			),
			RankedTracks AS (
				SELECT track_id, listen_count,
					   RANK() OVER (ORDER BY listen_count DESC) AS rank,
					   COUNT(*) OVER () AS total_count
				FROM TrackCounts
				ORDER BY listen_count DESC, track_id
				LIMIT ? OFFSET ?
			)
			SELECT r.track_id, twt.title, twt.musicbrainz_id, twt.release_id, rls.image, r.listen_count, r.rank, r.total_count
			FROM RankedTracks r
			JOIN tracks_with_title twt ON twt.id = r.track_id
			JOIN releases rls ON twt.release_id = rls.id
			ORDER BY r.rank, r.track_id`

		rows, err = s.conn(ctx).QueryContext(ctx, query, t1.Unix(), t2.Unix(), opts.Limit, offset)
	}

	if err != nil {
		return nil, fmt.Errorf("GetTopTracksPaginated: %w", err)
	}
	defer closeRows(&err, rows, "GetTopTracksPaginated")

	// Pre-allocate slice
	tracks := make([]db.RankedItem[*models.Track], 0, opts.Limit)
	var totalCount int64

	// Single iteration loop
	for rows.Next() {
		var t models.Track
		var mbzID, image sql.NullString
		var item db.RankedItem[*models.Track]

		// Scan totalCount directly alongside the row data
		if err := rows.Scan(&t.ID, &t.Title, &mbzID, &t.AlbumID, &image, &t.ListenCount, &item.Rank, &totalCount); err != nil {
			return nil, fmt.Errorf("GetTopTracksPaginated: scan: %w", err)
		}

		t.MbzID = parseNullableUUID(mbzID)
		t.Image = models.BuildImageList(parseNullableUUID(image))

		item.Item = &t
		tracks = append(tracks, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTopTracksPaginated: rows: %w", err)
	}
	// Close before the batched artist query so a single connection is free.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("GetTopTracksPaginated: close rows: %w", err)
	}

	trackIDs := make([]int32, 0, len(tracks))
	for i := range tracks {
		trackIDs = append(trackIDs, tracks[i].Item.ID)
	}
	artistsByTrack, err := s.artistsForTracks(ctx, trackIDs)
	if err != nil {
		return nil, err
	}
	for i := range tracks {
		tracks[i].Item.Artists = artistsByTrack[tracks[i].Item.ID]
	}

	return &db.PaginatedResponse[db.RankedItem[*models.Track]]{
		Items:        tracks,
		TotalCount:   totalCount,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(tracks)) < totalCount,
		CurrentPage:  int32(opts.Page),
	}, nil
}

// MergeTracks moves history from fromId to toId and returns the number of
// listens that could not be moved because toId already has a listen at the same
// timestamp. Those conflicting rows are preserved on the source track: the
// UNIQUE (track_id, listened_at) constraint cannot represent both rows on the
// target, and deleting them would lose history. As a result the source track is
// kept (not orphaned) when conflicts exist, and the caller can warn the user.
func (s *Sqlite) MergeTracks(ctx context.Context, fromId, toId int32, createRedirect bool) (int64, error) {
	if fromId == toId {
		return 0, errors.New("MergeTracks: source and target tracks must differ")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return 0, fmt.Errorf("MergeTracks: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// check if tracks are in different releases
	var fromRelease, toRelease int32
	if err := tx.QueryRowContext(ctx, `SELECT release_id FROM tracks WHERE id = ?`, fromId).Scan(&fromRelease); errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("MergeTracks: fetch release of source track: %w", db.ErrNotFound)
	} else if err != nil {
		return 0, fmt.Errorf("MergeTracks: fetch release of source track: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT release_id FROM tracks WHERE id = ?`, toId).Scan(&toRelease); errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("MergeTracks: fetch release of target track: %w", db.ErrNotFound)
	} else if err != nil {
		return 0, fmt.Errorf("MergeTracks: fetch release of target track: %w", err)
	}

	// Redirect every listen that does not collide with an existing
	// (track_id, listened_at) row on toId. Colliding rows stay on fromId.
	if _, err := tx.ExecContext(ctx,
		`UPDATE OR IGNORE listens SET track_id = ? WHERE track_id = ?`, toId, fromId); err != nil {
		return 0, fmt.Errorf("MergeTracks: redirect listens: %w", err)
	}
	// Rows still pointing at fromId are exactly the collisions IGNORE skipped.
	var conflicts int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM listens WHERE track_id = ?`, fromId).Scan(&conflicts); err != nil {
		return 0, fmt.Errorf("MergeTracks: count conflicting listens: %w", err)
	}

	if err := retargetTrackRedirects(ctx, tx, fromId, toId); err != nil {
		return 0, fmt.Errorf("MergeTracks: retarget redirects: %w", err)
	}
	if createRedirect {
		if err := createTrackRedirectsForMerge(ctx, tx, fromId, toId); err != nil {
			return 0, fmt.Errorf("MergeTracks: create redirects: %w", err)
		}
	}

	if fromRelease != toRelease {
		// associate fromId's artists with toId's release
		artistIDs, err := collectTrackArtistIDs(ctx, tx, fromId)
		if err != nil {
			return 0, fmt.Errorf("MergeTracks: fetch artists: %w", err)
		}
		for _, aid := range artistIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,0)`,
				aid, toRelease); err != nil {
				return 0, fmt.Errorf("MergeTracks: associate artist to release: %w", err)
			}
		}
	}

	if err := cleanOrphanedEntries(ctx, tx); err != nil {
		return 0, fmt.Errorf("MergeTracks: clean: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return conflicts, nil
}

func collectTrackArtistIDs(ctx context.Context, tx querier, trackID int32) (ids []int32, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT artist_id FROM artist_tracks WHERE track_id = ?`, trackID)
	if err != nil {
		return nil, err
	}
	defer closeRows(&err, rows, "collectTrackArtistIDs")
	for rows.Next() {
		var aid int32
		if err := rows.Scan(&aid); err != nil {
			return nil, err
		}
		ids = append(ids, aid)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Sqlite) CountTracks(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT track_id) FROM listens WHERE listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}

func (s *Sqlite) CountNewTracks(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM (
			SELECT track_id FROM listens
			GROUP BY track_id
			HAVING MIN(listened_at) BETWEEN ? AND ?
		)`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}

func (s *Sqlite) SearchTracks(ctx context.Context, q string) (out []*models.Track, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT DISTINCT t.id, t.title, t.musicbrainz_id, t.release_id, r.image
		FROM track_aliases ta
		JOIN tracks_with_title t ON ta.track_id = t.id
		JOIN releases r ON t.release_id = r.id
		WHERE ta.alias LIKE ? OR ta.alias LIKE ?
		LIMIT 50`,
		q+"%", "%"+q+"%",
	)
	if err != nil {
		return nil, fmt.Errorf("SearchTracks: %w", err)
	}
	defer closeRows(&err, rows, "SearchTracks")

	type candidate struct {
		track *models.Track
		score float64
	}
	seen := map[int32]float64{}
	var candidates []candidate

	for rows.Next() {
		var t models.Track
		var mbzID, image sql.NullString
		if err := rows.Scan(&t.ID, &t.Title, &mbzID, &t.AlbumID, &image); err != nil {
			return nil, fmt.Errorf("SearchTracks: scan: %w", err)
		}
		t.MbzID = parseNullableUUID(mbzID)
		t.Image = models.BuildImageList(parseNullableUUID(image))
		score := fuzzyScore(q, t.Title)
		if prev, ok := seen[t.ID]; !ok || score > prev {
			seen[t.ID] = score
			candidates = append(candidates, candidate{&t, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("SearchTracks: rows: %w", err)
	}
	// Close before the batched artist query so a single connection is free.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("SearchTracks: close rows: %w", err)
	}

	top := sliceTopN(candidates, func(c candidate) float64 { return c.score }, 8)
	trackIDs := make([]int32, 0, len(top))
	for _, c := range top {
		trackIDs = append(trackIDs, c.track.ID)
	}
	artistsByTrack, err := s.artistsForTracks(ctx, trackIDs)
	if err != nil {
		return nil, err
	}
	for _, c := range top {
		c.track.Artists = artistsByTrack[c.track.ID]
		out = append(out, c.track)
	}
	return out, nil
}
