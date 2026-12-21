package sqlite

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

// aliasSpec names the entity table and its alias table for shared alias operations.
type aliasSpec struct {
	entity     string
	table      string
	aliasTable string
	idColumn   string
}

var (
	artistAliasSpec = aliasSpec{entity: "artist", table: "artists", aliasTable: "artist_aliases", idColumn: "artist_id"}
	albumAliasSpec  = aliasSpec{entity: "album", table: "releases", aliasTable: "release_aliases", idColumn: "release_id"}
	trackAliasSpec  = aliasSpec{entity: "track", table: "tracks", aliasTable: "track_aliases", idColumn: "track_id"}
)

// collectAliasesTx loads existing aliases within tx and closes rows before
// the caller issues further statements on the same connection.
func collectAliasesTx(ctx context.Context, tx querier, table, idColumn string, id int32) (aliases []string, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT alias FROM `+table+` WHERE `+idColumn+` = ?`, id)
	if err != nil {
		return nil, err
	}
	defer closeRows(&err, rows, "collectAliases")
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return nil, err
		}
		aliases = append(aliases, alias)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return aliases, nil
}

// findPrimaryAliasTx returns the current primary alias and whether alias
// exists for the entity. Rows are closed before returning to the caller.
func findPrimaryAliasTx(ctx context.Context, tx querier, table, idColumn string, id int32, alias string) (primary string, exists bool, err error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT alias, is_primary FROM `+table+` WHERE `+idColumn+` = ?`, id)
	if err != nil {
		return "", false, err
	}
	defer closeRows(&err, rows, "findPrimaryAlias")
	for rows.Next() {
		var current string
		var isPrimary int
		if err := rows.Scan(&current, &isPrimary); err != nil {
			return "", false, err
		}
		if isPrimary == 1 {
			primary = current
		}
		if current == alias {
			exists = true
		}
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	return primary, exists, nil
}

// insertAliasesTx inserts non-primary aliases within tx, skipping existing ones.
func insertAliasesTx(ctx context.Context, tx querier, table, idColumn string, id int32, aliases []string, source string) error {
	aliases = append([]string(nil), aliases...)
	utils.Unique(&aliases)
	query := `INSERT OR IGNORE INTO ` + table + ` (` + idColumn + `, alias, source, is_primary) VALUES (?,?,?,0)`
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			return errors.New("aliases cannot be blank")
		}
		if _, err := tx.ExecContext(ctx, query, id, alias, source); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
	}
	return nil
}

func (s *Sqlite) saveAliases(ctx context.Context, op string, spec aliasSpec, id int32, aliases []string, source string) error {
	if id == 0 {
		return fmt.Errorf("%s: %s id not specified", op, spec.entity)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("%s: BeginTx: %w", op, err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := requireRow(ctx, tx, spec.table, id, op); err != nil {
		return err
	}
	existing, err := collectAliasesTx(ctx, tx, spec.aliasTable, spec.idColumn, id)
	if err != nil {
		return fmt.Errorf("%s: fetch existing: %w", op, err)
	}
	aliases = append(aliases, existing...)

	if err := insertAliasesTx(ctx, tx, spec.aliasTable, spec.idColumn, id, aliases, source); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return tx.Commit()
}

func (s *Sqlite) deleteAlias(ctx context.Context, op string, spec aliasSpec, id int32, alias string) error {
	res, err := s.conn(ctx).ExecContext(ctx,
		`DELETE FROM `+spec.aliasTable+` WHERE `+spec.idColumn+` = ? AND alias = ? AND is_primary = 0`,
		id, alias)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return requireRowAffected(res, op)
}

func (s *Sqlite) allAliases(ctx context.Context, op string, spec aliasSpec, id int32) (aliases []models.Alias, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx,
		`SELECT alias, source, is_primary FROM `+spec.aliasTable+` WHERE `+spec.idColumn+` = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer closeRows(&err, rows, op)
	for rows.Next() {
		var a models.Alias
		var isPrimary int
		if err := rows.Scan(&a.Alias, &a.Source, &isPrimary); err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		a.ID = id
		a.Primary = isPrimary == 1
		aliases = append(aliases, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: rows: %w", op, err)
	}
	return aliases, nil
}

func (s *Sqlite) setPrimaryAlias(ctx context.Context, op string, spec aliasSpec, id int32, alias string) error {
	if id == 0 {
		return fmt.Errorf("%s: %s id not specified", op, spec.entity)
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("%s: BeginTx: %w", op, err)
	}
	defer func() { _ = tx.Rollback() }()

	primary, exists, err := findPrimaryAliasTx(ctx, tx, spec.aliasTable, spec.idColumn, id, alias)
	if err != nil {
		return fmt.Errorf("%s: fetch: %w", op, err)
	}
	if primary == alias {
		return nil
	}
	if !exists {
		return fmt.Errorf("%s: alias does not exist: %w", op, db.ErrNotFound)
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE `+spec.aliasTable+` SET is_primary = 1 WHERE `+spec.idColumn+` = ? AND alias = ?`, id, alias); err != nil {
		return fmt.Errorf("%s: set new: %w", op, err)
	}
	if primary != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE `+spec.aliasTable+` SET is_primary = 0 WHERE `+spec.idColumn+` = ? AND alias = ?`, id, primary); err != nil {
			return fmt.Errorf("%s: clear old: %w", op, err)
		}
	}
	return tx.Commit()
}
