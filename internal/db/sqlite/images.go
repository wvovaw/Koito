package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
)

func (s *Sqlite) ImageHasAssociation(ctx context.Context, image uuid.UUID) (bool, error) {
	var exists int
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM artists WHERE image = ?
			UNION ALL
			SELECT 1 FROM releases WHERE image = ?
		)`, image.String(), image.String()).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("ImageHasAssociation: %w", err)
	}
	return exists == 1, nil
}

func (s *Sqlite) ImagesWithAssociations(ctx context.Context, ids []uuid.UUID) (associated map[uuid.UUID]bool, err error) {
	associated = make(map[uuid.UUID]bool)
	if len(ids) == 0 {
		return associated, nil
	}
	unique := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	inClause := placeholders(len(unique))
	args := make([]any, 0, len(unique)*2)
	for _, id := range unique {
		args = append(args, id.String())
	}
	for _, id := range unique {
		args = append(args, id.String())
	}
	query := `
		SELECT image FROM artists WHERE image IN (` + inClause + `)
		UNION
		SELECT image FROM releases WHERE image IN (` + inClause + `)`
	rows, err := s.conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("ImagesWithAssociations: %w", err)
	}
	defer closeRows(&err, rows, "ImagesWithAssociations")
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("ImagesWithAssociations: scan: %w", err)
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("ImagesWithAssociations: parse: %w", err)
		}
		associated[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ImagesWithAssociations: rows: %w", err)
	}
	return associated, nil
}

func (s *Sqlite) GetImageSource(ctx context.Context, image uuid.UUID) (string, error) {
	var src sql.NullString
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT image_source FROM artists WHERE image = ?
		UNION ALL
		SELECT image_source FROM releases WHERE image = ?
		LIMIT 1`,
		image.String(), image.String()).Scan(&src)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("GetImageSource: %w", db.ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("GetImageSource: %w", err)
	}
	return src.String, nil
}

func (s *Sqlite) GetUserUploadedImageIDs(ctx context.Context) ([]uuid.UUID, error) {
	ret := make([]uuid.UUID, 0)
	for _, query := range []string{
		`SELECT image FROM artists WHERE image_source = 'User Upload' AND image IS NOT NULL`,
		`SELECT image FROM releases WHERE image_source = 'User Upload' AND image IS NOT NULL`,
	} {
		ids, err := s.collectUserUploadedImageIDs(ctx, query)
		if err != nil {
			return nil, err
		}
		ret = append(ret, ids...)
	}
	return ret, nil
}

func (s *Sqlite) collectUserUploadedImageIDs(ctx context.Context, query string) (ids []uuid.UUID, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("GetUserUploadedImageIDs: %w", err)
	}
	defer closeRows(&err, rows, "GetUserUploadedImageIDs")
	for rows.Next() {
		var imgidstr string
		if err := rows.Scan(&imgidstr); err != nil {
			return nil, fmt.Errorf("GetUserUploadedImageIDs: rows.Scan: %w", err)
		}
		imgid, err := uuid.Parse(imgidstr)
		if err != nil {
			return nil, fmt.Errorf("GetUserUploadedImageIDs: uuid.Parse: %w", err)
		}
		ids = append(ids, imgid)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetUserUploadedImageIDs: rows: %w", err)
	}
	return ids, nil
}
