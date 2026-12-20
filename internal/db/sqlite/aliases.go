package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/gabehf/koito/internal/utils"
)

// insertAliasesTx inserts non-primary aliases within tx, skipping existing ones.
func insertAliasesTx(ctx context.Context, tx *sql.Tx, table, idColumn string, id int32, aliases []string, source string) error {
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
