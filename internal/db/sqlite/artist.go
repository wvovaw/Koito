package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

func (s *Sqlite) GetArtist(ctx context.Context, opts db.GetArtistOpts) (*models.Artist, error) {
	if opts.MusicBrainzID != uuid.Nil {
		var id int32
		err := s.conn(ctx).QueryRowContext(ctx,
			`SELECT id FROM artists WHERE musicbrainz_id = ? LIMIT 1`, opts.MusicBrainzID.String()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetArtist: by MbzID: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetArtist: by MbzID: %w", err)
		}
		opts.ID = id
	} else if opts.Name != "" {
		var id int32
		err := s.conn(ctx).QueryRowContext(ctx,
			`SELECT artist_id FROM artist_aliases WHERE alias = ? LIMIT 1`, opts.Name).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("GetArtist: by name: %w", db.ErrNotFound)
		}
		if err != nil {
			return nil, fmt.Errorf("GetArtist: by name: %w", err)
		}
		opts.ID = id
	}

	var mbzID, image, imageSrc sql.NullString
	var name, aliasesConcat, country, countrySource, resolutionReason sql.NullString
	var resolutionStatus string
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT a.id, a.musicbrainz_id, a.image, a.image_source, awn.name,
		       group_concat(aa.alias, '||') AS aliases,
		       a.country, a.country_source, a.resolution_status, a.resolution_reason
		FROM artists_with_name awn
		JOIN artists a ON a.id = awn.id
		LEFT JOIN artist_aliases aa ON aa.artist_id = a.id
		WHERE a.id = ?
		GROUP BY a.id`,
		opts.ID,
	).Scan(&opts.ID, &mbzID, &image, &imageSrc, &name, &aliasesConcat, &country, &countrySource, &resolutionStatus, &resolutionReason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("GetArtist: %w", db.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("GetArtist: %w", err)
	}

	var aliases []string
	if aliasesConcat.Valid && aliasesConcat.String != "" {
		aliases = strings.Split(aliasesConcat.String, "||")
		utils.Unique(&aliases)
	}

	var listenCount int64
	if err := s.conn(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM listens l JOIN artist_tracks at2 ON l.track_id = at2.track_id WHERE at2.artist_id = ?`,
		opts.ID).Scan(&listenCount); err != nil {
		return nil, fmt.Errorf("getArtistByID: listen count: %w", err)
	}

	var timeListened int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT COALESCE(SUM(t.duration), 0)
		FROM listens l JOIN tracks t ON l.track_id = t.id
		JOIN artist_tracks at2 ON t.id = at2.track_id
		WHERE at2.artist_id = ?`,
		opts.ID).Scan(&timeListened); err != nil {
		return nil, fmt.Errorf("getArtistByID: time listened: %w", err)
	}

	var firstListenUnix int64
	err = s.conn(ctx).QueryRowContext(ctx, `
		SELECT l.listened_at FROM listens l
		JOIN artist_tracks at2 ON l.track_id = at2.track_id
		WHERE at2.artist_id = ? ORDER BY l.listened_at ASC LIMIT 1`,
		opts.ID).Scan(&firstListenUnix)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("GetArtist: first listen: %w", err)
	}

	var rank int64
	if err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT rank FROM (
			SELECT at2.artist_id,
			       RANK() OVER (ORDER BY COUNT(*) DESC) AS rank
			FROM listens l JOIN artist_tracks at2 ON l.track_id = at2.track_id
			GROUP BY at2.artist_id
		) WHERE artist_id = ?`,
		opts.ID).Scan(&rank); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("getArtistByID: rank: %w", err)
	}

	return &models.Artist{
		ID:           opts.ID,
		MbzID:        parseNullableUUID(mbzID),
		Name:         name.String,
		Aliases:      aliases,
		Image:        models.BuildImageList(parseNullableUUID(image)),
		ListenCount:  listenCount,
		TimeListened: timeListened,
		FirstListen:  firstListenUnix,
		AllTimeRank:  rank,
		ArtistCountry: models.ArtistCountry{
			Country: country.String,
			Source:  models.InformationSource(countrySource.String),
		},
		ArtistResolution: models.ArtistResolution{
			Status: models.ArtistResolutionStatus(resolutionStatus),
			Reason: parseResolutionReason(resolutionReason),
		},
	}, nil
}

func parseResolutionReason(s sql.NullString) *models.ArtistResolutionReason {
	if !s.Valid || s.String == "" {
		return nil
	}
	reason := models.ArtistResolutionReason(s.String)
	return &reason
}

func artistResolutionColumns(hasMBID bool, country models.ArtistCountry, resolution models.ArtistResolution) (sql.NullString, sql.NullString, string, sql.NullString, error) {
	countryCol := sql.NullString{String: country.Country, Valid: country.Country != ""}
	status := resolution.Status
	if status == "" {
		status = models.ArtistResolutionPending
		if countryCol.Valid && hasMBID {
			status = models.ArtistResolutionResolved
		}
	}
	if status == models.ArtistResolutionResolved && !countryCol.Valid {
		return sql.NullString{}, sql.NullString{}, "", sql.NullString{}, errors.New("resolved artist resolution requires country")
	}
	if status == models.ArtistResolutionResolved && !hasMBID {
		return sql.NullString{}, sql.NullString{}, "", sql.NullString{}, errors.New("resolved artist resolution requires musicbrainz id")
	}
	var sourceCol sql.NullString
	if countryCol.Valid && country.Source != "" {
		sourceCol = sql.NullString{String: string(country.Source), Valid: true}
	}
	var reasonCol sql.NullString
	if status == models.ArtistResolutionNeedsReview && resolution.Reason != nil {
		reasonCol = sql.NullString{String: string(*resolution.Reason), Valid: true}
	}
	return countryCol, sourceCol, string(status), reasonCol, nil
}

func (s *Sqlite) SaveArtist(ctx context.Context, opts db.SaveArtistOpts) (*models.Artist, error) {
	opts.Name = strings.TrimSpace(opts.Name)
	if opts.Name == "" {
		return nil, errors.New("SaveArtist: name must not be blank")
	}
	countryCol, sourceCol, status, reasonCol, err := artistResolutionColumns(
		opts.MusicBrainzID != uuid.Nil,
		opts.Country,
		opts.Resolution,
	)
	if err != nil {
		return nil, fmt.Errorf("SaveArtist: %w", err)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("SaveArtist: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO artists (musicbrainz_id, image, image_source, country, country_source, resolution_status, resolution_reason) VALUES (?,?,?,?,?,?,?)`,
		nullableUUID(&opts.MusicBrainzID), nullableUUID(&opts.Image),
		sql.NullString{String: opts.ImageSrc, Valid: opts.ImageSrc != ""},
		countryCol, sourceCol, status, reasonCol,
	)
	if err != nil {
		return nil, wrapWriteError(err, "SaveArtist: insert")
	}
	id64, _ := res.LastInsertId()
	id := int32(id64)

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO artist_aliases (artist_id, alias, source, is_primary) VALUES (?,?,?,1)`,
		id, opts.Name, "Canonical"); err != nil {
		return nil, fmt.Errorf("SaveArtist: canonical alias: %w", err)
	}

	if len(opts.Aliases) > 0 {
		if err := insertAliasesTx(ctx, tx, "artist_aliases", "artist_id", id, opts.Aliases, "MusicBrainz"); err != nil {
			return nil, fmt.Errorf("SaveArtist: aliases: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("SaveArtist: commit: %w", err)
	}

	artist := &models.Artist{
		ID:      id,
		Name:    opts.Name,
		Aliases: []string{opts.Name},
		ArtistCountry: models.ArtistCountry{
			Country: countryCol.String,
		},
		ArtistResolution: models.ArtistResolution{
			Status: models.ArtistResolutionStatus(status),
			Reason: parseResolutionReason(reasonCol),
		},
	}
	if opts.MusicBrainzID != uuid.Nil {
		u := opts.MusicBrainzID
		artist.MbzID = &u
	}

	if len(opts.Aliases) > 0 {
		artist.Aliases = opts.Aliases
	}
	return artist, nil
}

func (s *Sqlite) SaveArtistAliases(ctx context.Context, id int32, aliases []string, source string) error {
	return s.saveAliases(ctx, "SaveArtistAliases", artistAliasSpec, id, aliases, source)
}

func (s *Sqlite) UpdateArtist(ctx context.Context, opts db.UpdateArtistOpts) error {
	if opts.ID == 0 {
		return errors.New("UpdateArtist: artist id not specified")
	}
	if opts.Image != uuid.Nil && opts.ImageSrc == "" {
		return errors.New("UpdateArtist: image source must be provided when updating an image")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateArtist: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "artists", opts.ID, "UpdateArtist"); err != nil {
		return err
	}
	if opts.MusicBrainzID != uuid.Nil {
		res, err := tx.ExecContext(ctx,
			`UPDATE artists SET musicbrainz_id = ? WHERE id = ?`,
			opts.MusicBrainzID.String(), opts.ID)
		if err != nil {
			return wrapWriteError(err, "UpdateArtist: mbzid")
		}
		if err := requireRowAffected(res, "UpdateArtist: mbzid"); err != nil {
			return err
		}
	}
	if opts.Image != uuid.Nil {
		res, err := tx.ExecContext(ctx,
			`UPDATE artists SET image = ?, image_source = ? WHERE id = ?`,
			opts.Image.String(), opts.ImageSrc, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateArtist: image: %w", err)
		}
		if err := requireRowAffected(res, "UpdateArtist: image"); err != nil {
			return err
		}
	}
	if opts.Resolution.Status != "" || (opts.Country.Country != "" && opts.Country.Source != "") {
		var existingMBID, existingCountry, existingCountrySource sql.NullString
		if err := tx.QueryRowContext(ctx,
			`SELECT musicbrainz_id, country, country_source FROM artists WHERE id = ?`, opts.ID).
			Scan(&existingMBID, &existingCountry, &existingCountrySource); err != nil {
			return fmt.Errorf("UpdateArtist: resolution state: %w", err)
		}
		hasMBID := opts.MusicBrainzID != uuid.Nil ||
			(existingMBID.Valid && strings.TrimSpace(existingMBID.String) != "")
		country := opts.Country
		switch {
		case opts.Country.Country == "":
			country = models.ArtistCountry{
				Country: existingCountry.String,
				Source:  models.InformationSource(existingCountrySource.String),
			}
		case opts.Country.Source == "" && existingCountry.Valid && existingCountry.String == opts.Country.Country:
			country.Source = models.InformationSource(existingCountrySource.String)
		}
		countryCol, sourceCol, status, reasonCol, err := artistResolutionColumns(
			hasMBID,
			country,
			opts.Resolution,
		)
		if err != nil {
			return fmt.Errorf("UpdateArtist: %w", err)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE artists SET country = ?, country_source = ?, resolution_status = ?, resolution_reason = ? WHERE id = ?`,
			countryCol, sourceCol, status, reasonCol, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateArtist: resolution: %w", err)
		}
		if err := requireRowAffected(res, "UpdateArtist: resolution"); err != nil {
			return err
		}
	}
	if opts.ResolutionCandidates != nil {
		if err := updateArtistResolutionCandidatesTx(ctx, tx, opts.ID, *opts.ResolutionCandidates); err != nil {
			return fmt.Errorf("UpdateArtist: resolution candidates: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) DeleteArtist(ctx context.Context, id int32) error {
	res, err := s.conn(ctx).ExecContext(ctx, `DELETE FROM artists WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("DeleteArtist: %w", err)
	}
	return requireRowAffected(res, "DeleteArtist")
}

func (s *Sqlite) DeleteArtistAlias(ctx context.Context, id int32, alias string) error {
	return s.deleteAlias(ctx, "DeleteArtistAlias", artistAliasSpec, id, alias)
}

func (s *Sqlite) GetAllArtistAliases(ctx context.Context, id int32) ([]models.Alias, error) {
	return s.allAliases(ctx, "GetAllArtistAliases", artistAliasSpec, id)
}

func (s *Sqlite) SetPrimaryArtistAlias(ctx context.Context, id int32, alias string) error {
	return s.setPrimaryAlias(ctx, "SetPrimaryArtistAlias", artistAliasSpec, id, alias)
}

func (s *Sqlite) GetArtistsForAlbum(ctx context.Context, id int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, awn.name, a.musicbrainz_id, a.image, ar.is_primary
		FROM artist_releases ar
		JOIN artists_with_name awn ON awn.id = ar.artist_id
		JOIN artists a ON a.id = ar.artist_id
		WHERE ar.release_id = ?
		ORDER BY ar.is_primary DESC, awn.name`,
		id)
	if err != nil {
		return nil, fmt.Errorf("GetArtistsForAlbum: %w", err)
	}
	defer closeRows(&err, rows, "GetArtistsForAlbum")
	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		var isPrimary int
		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &isPrimary); err != nil {
			return nil, fmt.Errorf("GetArtistsForAlbum: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		a.IsPrimary = isPrimary == 1
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetArtistsForAlbum: rows: %w", err)
	}
	return artists, nil
}

func (s *Sqlite) GetArtistsForTrack(ctx context.Context, id int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT a.id, awn.name, a.musicbrainz_id, a.image, at2.is_primary
		FROM artist_tracks at2
		JOIN artists_with_name awn ON awn.id = at2.artist_id
		JOIN artists a ON a.id = at2.artist_id
		WHERE at2.track_id = ?
		ORDER BY at2.is_primary DESC, awn.name`,
		id)
	if err != nil {
		return nil, fmt.Errorf("GetArtistsForTrack: %w", err)
	}
	defer closeRows(&err, rows, "GetArtistsForTrack")
	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		var isPrimary int
		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &isPrimary); err != nil {
			return nil, fmt.Errorf("GetArtistsForTrack: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		a.IsPrimary = isPrimary == 1
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetArtistsForTrack: rows: %w", err)
	}
	return artists, nil
}

func (s *Sqlite) GetTopArtistsPaginated(ctx context.Context, opts db.GetItemsOpts) (resp *db.PaginatedResponse[db.RankedItem[*models.Artist]], err error) {
	if opts.Limit == 0 {
		opts.Limit = defaultItemsPerPage
	}
	offset := (opts.Page - 1) * opts.Limit
	t1, t2 := db.TimeframeToTimeRange(opts.Timeframe)

	query := `
		WITH ArtistCounts AS (
			SELECT at2.artist_id, COUNT(*) AS listen_count
			FROM listens l
			JOIN artist_tracks at2 ON l.track_id = at2.track_id
			WHERE l.listened_at BETWEEN ? AND ?
			GROUP BY at2.artist_id
		),
		RankedArtists AS (
			SELECT artist_id,
			       listen_count,
			       RANK() OVER (ORDER BY listen_count DESC) AS rank,
			       COUNT(*) OVER () AS total_count
			FROM ArtistCounts
			ORDER BY listen_count DESC, artist_id
			LIMIT ? OFFSET ?
		)
		SELECT r.artist_id, awn.name, a.musicbrainz_id, a.image, r.listen_count, r.rank, r.total_count
		FROM RankedArtists r
		JOIN artists a ON a.id = r.artist_id
		JOIN artists_with_name awn ON awn.id = r.artist_id
		ORDER BY r.rank, r.artist_id`

	rows, err := s.conn(ctx).QueryContext(ctx, query, t1.Unix(), t2.Unix(), opts.Limit, offset)
	if err != nil {
		return nil, fmt.Errorf("GetTopArtistsPaginated: %w", err)
	}
	defer closeRows(&err, rows, "GetTopArtistsPaginated")

	artists := make([]db.RankedItem[*models.Artist], 0, opts.Limit)
	var totalCount int64

	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		var item db.RankedItem[*models.Artist]

		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image, &a.ListenCount, &item.Rank, &totalCount); err != nil {
			return nil, fmt.Errorf("GetTopArtistsPaginated: scan: %w", err)
		}

		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		item.Item = &a
		artists = append(artists, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetTopArtistsPaginated: rows: %w", err)
	}

	return &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
		Items:        artists,
		TotalCount:   totalCount,
		ItemsPerPage: int32(opts.Limit),
		HasNextPage:  int64(offset+len(artists)) < totalCount,
		CurrentPage:  int32(opts.Page),
	}, nil
}

func (s *Sqlite) ArtistsWithoutImages(ctx context.Context, from int32) (artists []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT id, musicbrainz_id, image, image_source, name
		FROM artists_with_name
		WHERE image IS NULL AND id > ?
		ORDER BY id ASC LIMIT 20`,
		from)
	if err != nil {
		return nil, fmt.Errorf("ArtistsWithoutImages: %w", err)
	}
	defer closeRows(&err, rows, "ArtistsWithoutImages")
	for rows.Next() {
		var a models.Artist
		var mbzID, image, imageSrc sql.NullString
		if err := rows.Scan(&a.ID, &mbzID, &image, &imageSrc, &a.Name); err != nil {
			return nil, fmt.Errorf("ArtistsWithoutImages: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		artists = append(artists, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ArtistsWithoutImages: rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("ArtistsWithoutImages: close rows: %w", err)
	}
	ids := make([]int32, 0, len(artists))
	for _, a := range artists {
		ids = append(ids, a.ID)
	}
	aliases, err := s.aliasesForEntities(ctx, "artist_aliases", "artist_id", ids)
	if err != nil {
		return nil, fmt.Errorf("ArtistsWithoutImages: aliases: %w", err)
	}
	for _, a := range artists {
		for _, alias := range aliases[a.ID] {
			a.Aliases = append(a.Aliases, alias.Alias)
		}
	}
	return artists, nil
}

func (s *Sqlite) SetPrimaryAlbumArtist(ctx context.Context, id int32, artistId int32, value bool) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SetPrimaryAlbumArtist: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var primary int32
	if err := tx.QueryRowContext(ctx,
		`SELECT artist_id FROM artist_releases WHERE release_id = ? AND is_primary = 1 LIMIT 1`, id).
		Scan(&primary); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SetPrimaryAlbumArtist: fetch primary: %w", err)
	}

	isPrimaryInt := 0
	if value {
		isPrimaryInt = 1
	}
	if value && primary == artistId {
		return nil
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE artist_releases SET is_primary = ? WHERE artist_id = ? AND release_id = ?`,
		isPrimaryInt, artistId, id)
	if err != nil {
		return fmt.Errorf("SetPrimaryAlbumArtist: update: %w", err)
	}
	if err := requireRowAffected(res, "SetPrimaryAlbumArtist: update"); err != nil {
		return err
	}
	if value && primary != 0 && primary != artistId {
		if _, err := tx.ExecContext(ctx,
			`UPDATE artist_releases SET is_primary = 0 WHERE artist_id = ? AND release_id = ?`,
			primary, id); err != nil {
			return fmt.Errorf("SetPrimaryAlbumArtist: clear old: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) SetPrimaryTrackArtist(ctx context.Context, id int32, artistId int32, value bool) error {
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("SetPrimaryTrackArtist: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var primary int32
	if err := tx.QueryRowContext(ctx,
		`SELECT artist_id FROM artist_tracks WHERE track_id = ? AND is_primary = 1 LIMIT 1`, id).
		Scan(&primary); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("SetPrimaryTrackArtist: fetch primary: %w", err)
	}

	isPrimaryInt := 0
	if value {
		isPrimaryInt = 1
	}
	if value && primary == artistId {
		return nil
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE artist_tracks SET is_primary = ? WHERE artist_id = ? AND track_id = ?`,
		isPrimaryInt, artistId, id)
	if err != nil {
		return fmt.Errorf("SetPrimaryTrackArtist: update: %w", err)
	}
	if err := requireRowAffected(res, "SetPrimaryTrackArtist: update"); err != nil {
		return err
	}
	if value && primary != 0 && primary != artistId {
		if _, err := tx.ExecContext(ctx,
			`UPDATE artist_tracks SET is_primary = 0 WHERE artist_id = ? AND track_id = ?`,
			primary, id); err != nil {
			return fmt.Errorf("SetPrimaryTrackArtist: clear old: %w", err)
		}
	}
	return tx.Commit()
}

func (s *Sqlite) MergeArtists(ctx context.Context, fromId, toId int32, replaceImage, transferMbid bool) error {
	if fromId == toId {
		return errors.New("MergeArtists: source and target artists must differ")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("MergeArtists: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, "artists", fromId, "MergeArtists: source"); err != nil {
		return err
	}
	if err := requireRow(ctx, tx, "artists", toId, "MergeArtists: target"); err != nil {
		return err
	}

	if replaceImage {
		var image, imageSrc sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT image, image_source FROM artists WHERE id = ?`, fromId).
			Scan(&image, &imageSrc); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("MergeArtists: fetch image: %w", err)
		}
		if image.Valid {
			if _, err := tx.ExecContext(ctx,
				`UPDATE artists SET image = ?, image_source = ? WHERE id = ?`,
				image, imageSrc, toId); err != nil {
				return fmt.Errorf("MergeArtists: update image: %w", err)
			}
		}
	}

	if transferMbid {
		var mbid, country, countrySource, resolutionReason sql.NullString
		var resolutionStatus string
		if err := tx.QueryRowContext(ctx,
			`SELECT musicbrainz_id, country, country_source, resolution_status, resolution_reason FROM artists WHERE id = ?`,
			fromId,
		).Scan(&mbid, &country, &countrySource, &resolutionStatus, &resolutionReason); err != nil {
			return fmt.Errorf("MergeArtists: fetch musicbrainz state: %w", err)
		}
		if !mbid.Valid || strings.TrimSpace(mbid.String) == "" {
			return fmt.Errorf("MergeArtists: source artist has no musicbrainz id: %w", db.ErrInvalidInput)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE artists SET musicbrainz_id = NULL WHERE id = ?`, fromId); err != nil {
			return fmt.Errorf("MergeArtists: clear source musicbrainz id: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE artists
			SET musicbrainz_id = ?, country = ?, country_source = ?, resolution_status = ?, resolution_reason = ?,
			    resolution_candidates_fetched_at = NULL
			WHERE id = ?`,
			mbid, country, countrySource, resolutionStatus, resolutionReason, toId); err != nil {
			return wrapWriteError(err, "MergeArtists: transfer musicbrainz id")
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM artist_resolution_candidates WHERE artist_id = ?`, toId); err != nil {
			return fmt.Errorf("MergeArtists: clear target resolution candidates: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO artist_aliases (artist_id, alias, source, is_primary)
		SELECT ?, alias, source, 0 FROM artist_aliases WHERE artist_id = ?`, toId, fromId); err != nil {
		return fmt.Errorf("MergeArtists: copy aliases: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE artist_tracks SET is_primary = 1
		WHERE artist_id = ? AND is_primary = 0
		  AND track_id IN (
			SELECT track_id FROM artist_tracks WHERE artist_id = ? AND is_primary = 1
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM artist_tracks other
			WHERE other.track_id = artist_tracks.track_id
			  AND other.artist_id NOT IN (?, ?)
			  AND other.is_primary = 1
		  )`, toId, fromId, fromId, toId); err != nil {
		return fmt.Errorf("MergeArtists: preserve track primary: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE artist_releases SET is_primary = 1
		WHERE artist_id = ? AND is_primary = 0
		  AND release_id IN (
			SELECT release_id FROM artist_releases WHERE artist_id = ? AND is_primary = 1
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM artist_releases other
			WHERE other.release_id = artist_releases.release_id
			  AND other.artist_id NOT IN (?, ?)
			  AND other.is_primary = 1
		  )`, toId, fromId, fromId, toId); err != nil {
		return fmt.Errorf("MergeArtists: preserve release primary: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM artist_tracks WHERE artist_id = ? AND track_id IN (
			SELECT track_id FROM artist_tracks WHERE artist_id = ?
		)`, fromId, toId); err != nil {
		return fmt.Errorf("MergeArtists: delete conflicting tracks: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM artist_releases WHERE artist_id = ? AND release_id IN (
			SELECT release_id FROM artist_releases WHERE artist_id = ?
		)`, fromId, toId); err != nil {
		return fmt.Errorf("MergeArtists: delete conflicting releases: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE artist_tracks SET artist_id = ? WHERE artist_id = ?`, toId, fromId); err != nil {
		return fmt.Errorf("MergeArtists: update tracks: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE artist_releases SET artist_id = ? WHERE artist_id = ?`, toId, fromId); err != nil {
		return fmt.Errorf("MergeArtists: update releases: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM artists WHERE id = ?`, fromId); err != nil {
		return fmt.Errorf("MergeArtists: delete from: %w", err)
	}
	return tx.Commit()
}
