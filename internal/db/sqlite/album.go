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

func (s *Sqlite) GetAlbum(ctx context.Context, opts db.GetAlbumOpts) (*models.Album, error) {
	if opts.MusicBrainzID != uuid.Nil {
		var id int32
		err := s.conn(ctx).QueryRowContext(ctx,
			`SELECT id FROM releases WHERE musicbrainz_id = ? LIMIT 1`, opts.MusicBrainzID.String()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetAlbum: by MbzID: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetAlbum: by MbzID: %w", err)
		}
		opts.ID = id
	} else if opts.ArtistID != 0 && opts.Title != "" {
		var id int32
		err := s.conn(ctx).QueryRowContext(ctx, `
			SELECT r.id FROM releases_with_title r
			JOIN artist_releases ar ON r.id = ar.release_id
			WHERE r.title = ? AND ar.artist_id = ? LIMIT 1`,
			opts.Title, opts.ArtistID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetAlbum: by artist+title: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetAlbum: by artist+title: %w", err)
		}
		opts.ID = id
	} else if opts.ArtistID != 0 && len(opts.Titles) > 0 {
		id, err := s.releaseByArtistAndTitles(ctx, opts.ArtistID, opts.Titles, false)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetAlbum: by artist+titles: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetAlbum: by artist+titles: %w", err)
		}
		opts.ID = id
	}

	return s.getAlbumByID(ctx, opts.ID)
}

func (s *Sqlite) getAlbumByID(ctx context.Context, id int32) (*models.Album, error) {
	var ret models.Album
	var mbzID, image, imageSrc sql.NullString
	var variousArtists int
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT id, musicbrainz_id, image, image_source, various_artists, title
		FROM releases_with_title WHERE id = ? LIMIT 1`, id).
		Scan(&ret.ID, &mbzID, &image, &imageSrc, &variousArtists, &ret.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getAlbumByID: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("getAlbumByID: %w", err)
	}
	ret.MbzID = parseNullableUUID(mbzID)
	ret.Image = models.BuildImageList(parseNullableUUID(image))
	ret.VariousArtists = variousArtists == 1

	artists, err := s.artistsForRelease(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getAlbumByID: artists: %w", err)
	}
	ret.Artists = artists

	var listenCount int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM listens l JOIN tracks t ON l.track_id = t.id WHERE t.release_id = ?`,
		id).Scan(&listenCount); err != nil {
		return nil, fmt.Errorf("getAlbumByID: listen count: %w", err)
	}
	ret.ListenCount = listenCount

	var timeListened int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COALESCE(SUM(t.duration), 0)
		FROM listens l JOIN tracks t ON l.track_id = t.id WHERE t.release_id = ?`,
		id).Scan(&timeListened); err != nil {
		return nil, fmt.Errorf("getAlbumByID: time listened: %w", err)
	}
	ret.TimeListened = timeListened

	var firstListenUnix int64
	err = s.conn(ctx).QueryRowContext(ctx, `
		SELECT l.listened_at FROM listens l JOIN tracks t ON l.track_id = t.id
		WHERE t.release_id = ? ORDER BY l.listened_at ASC LIMIT 1`, id).Scan(&firstListenUnix)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getAlbumByID: first listen: %w", err)
	}
	ret.FirstListen = firstListenUnix

	var rank int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT rank FROM (
			SELECT t.release_id,
			       RANK() OVER (ORDER BY COUNT(*) DESC) AS rank
			FROM listens l JOIN tracks t ON l.track_id = t.id
			GROUP BY t.release_id
		) WHERE release_id = ?`, id).Scan(&rank); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getAlbumByID: rank: %w", err)
	}
	ret.AllTimeRank = rank

	return &ret, nil
}

func (s *Sqlite) releaseByArtistAndTitles(ctx context.Context, artistID int32, titles []string, requireNoMbzID bool) (int32, error) {
	if len(titles) == 0 {
		return 0, errors.New("releaseByArtistAndTitles: no titles provided")
	}
	placeholders := strings.Repeat("?,", len(titles))
	placeholders = placeholders[:len(placeholders)-1]

	noMbz := ""
	if requireNoMbzID {
		noMbz = " AND r.musicbrainz_id IS NULL"
	}
	query := fmt.Sprintf(`
		SELECT r.id FROM releases_with_title r
		JOIN artist_releases ar ON r.id = ar.release_id
		WHERE r.title IN (%s) AND ar.artist_id = ?%s LIMIT 1`, placeholders, noMbz)

	args := make([]any, len(titles)+1)
	for i, t := range titles {
		args[i] = t
	}
	args[len(titles)] = artistID

	var id int32
	err := s.conn(ctx).QueryRowContext(ctx, query, args...).Scan(&id)
	return id, err
}

func (s *Sqlite) GetAlbumWithNoMbzIDByTitles(ctx context.Context, artistId int32, titles []string) (*models.Album, error) {
	if artistId == 0 || len(titles) == 0 {
		return nil, errors.New("GetAlbumWithNoMbzIDByTitles: insufficient information")
	}
	id, err := s.releaseByArtistAndTitles(ctx, artistId, titles, true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("GetAlbumWithNoMbzIDByTitles: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("GetAlbumWithNoMbzIDByTitles: %w", err)
	}
	return s.getAlbumByID(ctx, id)
}

func (s *Sqlite) SaveAlbum(ctx context.Context, opts db.SaveAlbumOpts) (*models.Album, error) {
	if len(opts.ArtistIDs) < 1 {
		return nil, errors.New("SaveAlbum: required parameter 'ArtistIDs' missing")
	}
	if slices.Contains(opts.ArtistIDs, 0) {
		return nil, errors.New("SaveAlbum: none of 'ArtistIDs' may be 0")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("SaveAlbum: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	variousArtistsInt := 0
	if opts.VariousArtists {
		variousArtistsInt = 1
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO releases (musicbrainz_id, various_artists, image, image_source) VALUES (?,?,?,?)`,
		nullableUUID(&opts.MusicBrainzID), variousArtistsInt,
		nullableUUID(&opts.Image),
		sql.NullString{String: opts.ImageSrc, Valid: opts.ImageSrc != ""},
	)
	if err != nil {
		return nil, wrapWriteError(err, "SaveAlbum: insert")
	}
	id64, _ := res.LastInsertId()
	id := int32(id64)

	for i, artistID := range opts.ArtistIDs {
		isPrimary := 0
		if i == 0 {
			isPrimary = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,?)`,
			artistID, id, isPrimary); err != nil {
			return nil, fmt.Errorf("SaveAlbum: associate artist: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO release_aliases (release_id, alias, source, is_primary) VALUES (?,?,?,1)`,
		id, opts.Title, "Canonical"); err != nil {
		return nil, fmt.Errorf("SaveAlbum: canonical alias: %w", err)
	}

	if len(opts.Aliases) > 0 {
		if err := insertAliasesTx(ctx, tx, "release_aliases", "release_id", id, opts.Aliases, "MusicBrainz"); err != nil {
			return nil, fmt.Errorf("SaveAlbum: aliases: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("SaveAlbum: commit: %w", err)
	}

	ret := &models.Album{
		ID:             id,
		Title:          opts.Title,
		VariousArtists: opts.VariousArtists,
	}
	if opts.MusicBrainzID != uuid.Nil {
		u := opts.MusicBrainzID
		ret.MbzID = &u
	}
	if opts.Image != uuid.Nil {
		u := opts.Image
		ret.Image = models.BuildImageList(&u)
	}
	return ret, nil
}

func (s *Sqlite) SaveAlbumAliases(ctx context.Context, id int32, aliases []string, source string) error {
	if id == 0 {
		return errors.New("SaveAlbumAliases: album id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SaveAlbumAliases: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "releases", id, "SaveAlbumAliases"); err != nil {
		return err
	}
	existing, err := collectAliasesTx(ctx, tx, "release_aliases", "release_id", id)
	if err != nil {
		return fmt.Errorf("SaveAlbumAliases: fetch existing: %w", err)
	}
	aliases = append(aliases, existing...)

	if err := insertAliasesTx(ctx, tx, "release_aliases", "release_id", id, aliases, source); err != nil {
		return fmt.Errorf("SaveAlbumAliases: %w", err)
	}
	return tx.Commit()
}

func (s *Sqlite) UpdateAlbum(ctx context.Context, opts db.UpdateAlbumOpts) error {
	if opts.ID == 0 {
		return errors.New("UpdateAlbum: missing album id")
	}
	if opts.Image != uuid.Nil && opts.ImageSrc == "" {
		return errors.New("UpdateAlbum: image source must be provided when updating an image")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateAlbum: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "releases", opts.ID, "UpdateAlbum"); err != nil {
		return err
	}
	if opts.MusicBrainzID != uuid.Nil {
		res, err := tx.ExecContext(ctx,
			`UPDATE releases SET musicbrainz_id = ? WHERE id = ?`,
			opts.MusicBrainzID.String(), opts.ID)
		if err != nil {
			return wrapWriteError(err, "UpdateAlbum: mbzid")
		}
		if err := requireRowAffected(res, "UpdateAlbum: mbzid"); err != nil {
			return err
		}
	}
	if opts.Image != uuid.Nil {
		res, err := tx.ExecContext(ctx,
			`UPDATE releases SET image = ?, image_source = ? WHERE id = ?`,
			opts.Image.String(), opts.ImageSrc, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateAlbum: image: %w", err)
		}
		if err := requireRowAffected(res, "UpdateAlbum: image"); err != nil {
			return err
		}
	}
	if opts.VariousArtistsUpdate {
		v := 0
		if opts.VariousArtistsValue {
			v = 1
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE releases SET various_artists = ? WHERE id = ?`, v, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateAlbum: various_artists: %w", err)
		}
		if err := requireRowAffected(res, "UpdateAlbum: various_artists"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Sqlite) DeleteAlbum(ctx context.Context, id int32) error {
	res, err := s.conn(ctx).ExecContext(ctx, `DELETE FROM releases WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("DeleteAlbum: %w", err)
	}
	return requireRowAffected(res, "DeleteAlbum")
}

func (s *Sqlite) DeleteAlbumAlias(ctx context.Context, id int32, alias string) error {
	res, err := s.conn(ctx).ExecContext(ctx,
		`DELETE FROM release_aliases WHERE release_id = ? AND alias = ? AND is_primary = 0`,
		id, alias)
	if err != nil {
		return fmt.Errorf("DeleteAlbumAlias: %w", err)
	}
	return requireRowAffected(res, "DeleteAlbumAlias")
}

func (s *Sqlite) GetAllAlbumAliases(ctx context.Context, id int32) (aliases []models.Alias, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx,
		`SELECT alias, source, is_primary FROM release_aliases WHERE release_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("GetAllAlbumAliases: %w", err)
	}
	defer closeRows(&err, rows, "GetAllAlbumAliases")
	for rows.Next() {
		var a models.Alias
		var isPrimary int
		if err := rows.Scan(&a.Alias, &a.Source, &isPrimary); err != nil {
			return nil, fmt.Errorf("GetAllAlbumAliases: scan: %w", err)
		}
		a.ID = id
		a.Primary = isPrimary == 1
		aliases = append(aliases, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetAllAlbumAliases: rows: %w", err)
	}
	return aliases, nil
}

func (s *Sqlite) SetPrimaryAlbumAlias(ctx context.Context, id int32, alias string) error {
	if id == 0 {
		return errors.New("SetPrimaryAlbumAlias: album id not specified")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SetPrimaryAlbumAlias: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	primary, exists, err := findPrimaryAliasTx(ctx, tx, "release_aliases", "release_id", id, alias)
	if err != nil {
		return fmt.Errorf("SetPrimaryAlbumAlias: fetch: %w", err)
	}
	if primary == alias {
		return nil
	}
	if !exists {
		return fmt.Errorf("SetPrimaryAlbumAlias: alias does not exist: %w", db.ErrNotFound)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE release_aliases SET is_primary = 1 WHERE release_id = ? AND alias = ?`, id, alias); err != nil {
		return fmt.Errorf("SetPrimaryAlbumAlias: set new: %w", err)
	}
	if primary != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE release_aliases SET is_primary = 0 WHERE release_id = ? AND alias = ?`, id, primary); err != nil {
			return fmt.Errorf("SetPrimaryAlbumAlias: clear old: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) AddArtistsToAlbum(ctx context.Context, opts db.AddArtistsToAlbumOpts) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("AddArtistsToAlbum: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, artistID := range opts.ArtistIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,0)`,
			artistID, opts.AlbumID); err != nil {
			return fmt.Errorf("AddArtistsToAlbum: insert: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) GetTopAlbumsPaginated(ctx context.Context, opts db.GetItemsOpts) (resp *db.PaginatedResponse[db.RankedItem[*models.Album]], err error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	var rows *sql.Rows

	if opts.ArtistID != 0 {
		query := `
			WITH AlbumCounts AS (
				SELECT t.release_id, COUNT(*) AS listen_count
				FROM listens l
				JOIN tracks t ON l.track_id = t.id
				JOIN artist_releases ar ON t.release_id = ar.release_id
				WHERE ar.artist_id = ? AND l.listened_at BETWEEN ? AND ?
				GROUP BY t.release_id
			),
			RankedAlbums AS (
				SELECT release_id, listen_count,
					   RANK() OVER (ORDER BY listen_count DESC) AS rank,
					   COUNT(*) OVER () AS total_count
				FROM AlbumCounts
				ORDER BY listen_count DESC, release_id
				LIMIT ? OFFSET ?
			)
			SELECT r.release_id, rwt.title, rwt.musicbrainz_id, rwt.image, rwt.various_artists, r.listen_count, r.rank, r.total_count
			FROM RankedAlbums r
			JOIN releases_with_title rwt ON rwt.id = r.release_id
			ORDER BY r.rank, r.release_id`

		rows, err = s.conn(ctx).QueryContext(ctx, query, opts.ArtistID, t1.Unix(), t2.Unix(), opts.Limit, offset)
	} else {
		query := `
			WITH AlbumCounts AS (
				SELECT t.release_id, COUNT(*) AS listen_count
				FROM listens l
				JOIN tracks t ON l.track_id = t.id
				WHERE l.listened_at BETWEEN ? AND ?
				GROUP BY t.release_id
			),
			RankedAlbums AS (
				SELECT release_id, listen_count,
					   RANK() OVER (ORDER BY listen_count DESC) AS rank,
					   COUNT(*) OVER () AS total_count
				FROM AlbumCounts
				ORDER BY listen_count DESC, release_id
				LIMIT ? OFFSET ?
			)
			SELECT r.release_id, rwt.title, rwt.musicbrainz_id, rwt.image, rwt.various_artists, r.listen_count, r.rank, r.total_count
			FROM RankedAlbums r
			JOIN releases_with_title rwt ON rwt.id = r.release_id
			ORDER BY r.rank, r.release_id`

		rows, err = s.conn(ctx).QueryContext(ctx, query, t1.Unix(), t2.Unix(), opts.Limit, offset)
	}

	if err != nil {
		return nil, fmt.Errorf("GetTopAlbumsPaginated: %w", err)
	}
	defer closeRows(&err, rows, "GetTopAlbumsPaginated")

	// Pre-allocate slice
	albums := make([]db.RankedItem[*models.Album], 0, opts.Limit)
	var totalCount int64

	for rows.Next() {
		var a models.Album
		var mbzID, image sql.NullString
		var variousArtists int
		var item db.RankedItem[*models.Album]

		if err := rows.Scan(&a.ID, &a.Title, &mbzID, &image, &variousArtists, &a.ListenCount, &item.Rank, &totalCount); err != nil {
			return nil, fmt.Errorf("GetTopAlbumsPaginated: scan: %w", err)
		}

		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		a.VariousArtists = variousArtists == 1

		item.Item = &a
		albums = append(albums, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTopAlbumsPaginated: rows: %w", err)
	}
	// Close before the batched artist query so a single connection is free.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("GetTopAlbumsPaginated: close rows: %w", err)
	}

	releaseIDs := make([]int32, 0, len(albums))
	for i := range albums {
		releaseIDs = append(releaseIDs, albums[i].Item.ID)
	}
	artistsByRelease, err := s.artistsForReleases(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}
	for i := range albums {
		albums[i].Item.Artists = artistsByRelease[albums[i].Item.ID]
	}

	return &db.PaginatedResponse[db.RankedItem[*models.Album]]{
		Items:        albums,
		TotalCount:   totalCount,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(albums)) < totalCount,
		CurrentPage:  int32(opts.Page),
	}, nil
}

func (s *Sqlite) AlbumsWithoutImages(ctx context.Context, from int32) (albums []*models.Album, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT id, musicbrainz_id, image, image_source, various_artists, title
		FROM releases_with_title
		WHERE image IS NULL AND id > ?
		ORDER BY id ASC LIMIT 20`,
		from)
	if err != nil {
		return nil, fmt.Errorf("AlbumsWithoutImages: %w", err)
	}
	defer closeRows(&err, rows, "AlbumsWithoutImages")
	type albumRow struct {
		album          models.Album
		variousArtists int
	}
	var raw []albumRow
	for rows.Next() {
		var r albumRow
		var mbzID, image, imageSrc sql.NullString
		if err := rows.Scan(&r.album.ID, &mbzID, &image, &imageSrc, &r.variousArtists, &r.album.Title); err != nil {
			return nil, fmt.Errorf("AlbumsWithoutImages: scan: %w", err)
		}
		r.album.MbzID = parseNullableUUID(mbzID)
		r.album.Image = models.BuildImageList(parseNullableUUID(image))
		raw = append(raw, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("AlbumsWithoutImages: rows: %w", err)
	}
	// Close before the batched artist query so a single connection is free.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("AlbumsWithoutImages: close rows: %w", err)
	}
	releaseIDs := make([]int32, 0, len(raw))
	for _, r := range raw {
		releaseIDs = append(releaseIDs, r.album.ID)
	}
	artistsByRelease, err := s.artistsForReleases(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range raw {
		a := r.album
		a.VariousArtists = r.variousArtists == 1
		a.Artists = artistsByRelease[a.ID]
		albums = append(albums, &a)
	}
	return albums, nil
}

func (s *Sqlite) MergeAlbums(ctx context.Context, fromId, toId int32, replaceImage bool) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("MergeAlbums: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "releases", fromId, "MergeAlbums: source"); err != nil {
		return err
	}
	if err := requireRow(ctx, tx, "releases", toId, "MergeAlbums: target"); err != nil {
		return err
	}

	// fetch artists from fromId before moving tracks (for re-association)
	fromArtists, err := s.artistsForRelease(withTx(ctx, tx), fromId)
	if err != nil {
		return fmt.Errorf("MergeAlbums: fetch from artists: %w", err)
	}

	if replaceImage {
		var image, imageSrc sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT image, image_source FROM releases WHERE id = ?`, fromId).
			Scan(&image, &imageSrc); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("MergeAlbums: fetch image: %w", err)
		}
		if image.Valid {
			if _, err := tx.ExecContext(ctx,
				`UPDATE releases SET image = ?, image_source = ? WHERE id = ?`,
				image, imageSrc, toId); err != nil {
				return fmt.Errorf("MergeAlbums: update image: %w", err)
			}
		}
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE tracks SET release_id = ? WHERE release_id = ?`, toId, fromId); err != nil {
		return fmt.Errorf("MergeAlbums: move tracks: %w", err)
	}

	for _, artist := range fromArtists {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO artist_releases (artist_id, release_id, is_primary) VALUES (?,?,0)`,
			artist.ID, toId); err != nil {
			return fmt.Errorf("MergeAlbums: associate artist: %w", err)
		}
	}

	if err := cleanOrphanedEntries(ctx, tx); err != nil {
		return fmt.Errorf("MergeAlbums: clean: %w", err)
	}
	return tx.Commit()
}

func (s *Sqlite) CountAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT t.release_id)
		FROM listens l JOIN tracks t ON l.track_id = t.id
		WHERE l.listened_at BETWEEN ? AND ?`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}

func (s *Sqlite) CountNewAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error) {
	t1, t2 := db.TimeframeToTimeRange(timeframe)
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COUNT(*) FROM (
			SELECT t.release_id FROM listens l JOIN tracks t ON l.track_id = t.id
			GROUP BY t.release_id
			HAVING MIN(l.listened_at) BETWEEN ? AND ?
		)`,
		t1.Unix(), t2.Unix()).Scan(&count)
	return count, err
}
