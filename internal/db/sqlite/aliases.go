package sqlite

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/utils"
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
