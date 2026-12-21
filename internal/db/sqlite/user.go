package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	moderncsqlite "modernc.org/sqlite"
	sqlite3lib "modernc.org/sqlite/lib"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

const (
	maxUsernameLength = 32
	minUsernameLength = 1
	maxPasswordLength = 128
	minPasswordLength = 8
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func validateUsername(username string) error {
	length := utf8.RuneCountInString(username)
	if length < minUsernameLength || length > maxUsernameLength {
		return fmt.Errorf("%w: username must be between 1 and 32 characters", db.ErrInvalidInput)
	}
	if !usernameRegex.MatchString(username) {
		return fmt.Errorf("%w: username can only contain [a-zA-Z0-9_.-]", db.ErrInvalidInput)
	}
	return nil
}

func validateAndNormalizePassword(password string) (string, error) {
	length := utf8.RuneCountInString(password)
	if length < minPasswordLength {
		return "", fmt.Errorf("%w: password must be at least 8 characters long", db.ErrInvalidInput)
	}
	if length > maxPasswordLength {
		runes := []rune(password)
		password = string(runes[:maxPasswordLength])
	}
	return password, nil
}

func (s *Sqlite) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	var u models.User
	var role string
	err := s.conn(ctx).QueryRowContext(ctx,
		`SELECT id, username, role, password FROM users WHERE username = ?`,
		strings.ToLower(username)).Scan(&u.ID, &u.Username, &role, &u.Password)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("GetUserByUsername: %w", err)
	}
	u.Role = models.UserRole(role)
	return &u, nil
}

func (s *Sqlite) GetAdminUser(ctx context.Context) (*models.User, error) {
	var u models.User
	var role string
	err := s.conn(ctx).QueryRowContext(ctx,
		`SELECT id, username, role, password FROM users WHERE role = 'admin' LIMIT 1`,
	).Scan(&u.ID, &u.Username, &role, &u.Password)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("GetAdminUser: %w", err)
	}
	u.Role = models.UserRole(role)
	return &u, nil
}

func (s *Sqlite) GetUserByApiKey(ctx context.Context, key string) (*models.User, error) {
	var u models.User
	var role string
	err := s.conn(ctx).QueryRowContext(ctx, `
		SELECT u.id, u.username, u.role, u.password
		FROM users u JOIN api_keys ak ON u.id = ak.user_id
		WHERE ak.key = ? LIMIT 1`, key).Scan(&u.ID, &u.Username, &role, &u.Password)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("GetUserByApiKey: %w", err)
	}
	u.Role = models.UserRole(role)
	return &u, nil
}

func (s *Sqlite) SaveUser(ctx context.Context, opts db.SaveUserOpts) (*models.User, error) {
	if err := validateUsername(opts.Username); err != nil {
		return nil, fmt.Errorf("SaveUser: %w", err)
	}
	pw, err := validateAndNormalizePassword(opts.Password)
	if err != nil {
		return nil, fmt.Errorf("SaveUser: %w", err)
	}
	if opts.Role == "" {
		opts.Role = models.UserRoleUser
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("SaveUser: bcrypt: %w", err)
	}
	res, err := s.conn(ctx).ExecContext(ctx,
		`INSERT INTO users (username, role, password) VALUES (?,?,?)`,
		strings.ToLower(opts.Username), string(opts.Role), hash,
	)
	if err != nil {
		return nil, wrapWriteError(err, "SaveUser: insert")
	}
	id64, _ := res.LastInsertId()
	return &models.User{
		ID:       int32(id64),
		Username: strings.ToLower(opts.Username),
		Role:     opts.Role,
	}, nil
}

func (s *Sqlite) UpdateUser(ctx context.Context, opts db.UpdateUserOpts) error {
	if opts.ID == 0 {
		return errors.New("UpdateUser: user id is required")
	}
	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("UpdateUser: BeginTx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if opts.Username != "" {
		if err := validateUsername(opts.Username); err != nil {
			return fmt.Errorf("UpdateUser: %w", err)
		}
	}
	var password string
	if opts.Password != "" {
		pw, err := validateAndNormalizePassword(opts.Password)
		if err != nil {
			return fmt.Errorf("UpdateUser: %w", err)
		}
		password = pw
	}
	if opts.Username == "" && opts.Password == "" {
		if err := requireRow(ctx, tx, "users", opts.ID, "UpdateUser"); err != nil {
			return err
		}
		return tx.Commit()
	}
	if opts.Username != "" {
		res, err := tx.ExecContext(ctx,
			`UPDATE users SET username = ? WHERE id = ?`,
			strings.ToLower(opts.Username), opts.ID)
		if err != nil {
			return wrapWriteError(err, "UpdateUser: username")
		}
		if err := requireRowAffected(res, "UpdateUser: username"); err != nil {
			return err
		}
	}
	if opts.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("UpdateUser: bcrypt: %w", err)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE users SET password = ? WHERE id = ?`, hash, opts.ID)
		if err != nil {
			return fmt.Errorf("UpdateUser: password: %w", err)
		}
		if err := requireRowAffected(res, "UpdateUser: password"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func isUniqueConstraintError(err error) bool {
	var sqliteErr *moderncsqlite.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.Code() == sqlite3lib.SQLITE_CONSTRAINT_UNIQUE
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func (s *Sqlite) SaveApiKey(ctx context.Context, opts db.SaveApiKeyOpts) (*models.ApiKey, error) {
	now := time.Now().Unix()
	res, err := s.conn(ctx).ExecContext(ctx,
		`INSERT INTO api_keys (key, user_id, created_at, label) VALUES (?,?,?,?)`,
		opts.Key, opts.UserID, now, opts.Label,
	)
	if err != nil {
		return nil, wrapWriteError(err, "SaveApiKey")
	}
	id64, _ := res.LastInsertId()
	// The stored value is a hash supplied by the caller; never echo it back.
	return &models.ApiKey{
		ID:        int32(id64),
		UserID:    opts.UserID,
		Label:     opts.Label,
		CreatedAt: time.Unix(now, 0).UTC(),
	}, nil
}

func (s *Sqlite) GetApiKeysByUserID(ctx context.Context, id int32) (keys []models.ApiKey, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx,
		`SELECT id, user_id, label, created_at FROM api_keys WHERE user_id = ?`, id)
	if err != nil {
		return nil, fmt.Errorf("GetApiKeysByUserID: %w", err)
	}
	defer closeRows(&err, rows, "GetApiKeysByUserID")
	keys = make([]models.ApiKey, 0)
	for rows.Next() {
		var k models.ApiKey
		var createdAt int64
		if err := rows.Scan(&k.ID, &k.UserID, &k.Label, &createdAt); err != nil {
			return nil, fmt.Errorf("GetApiKeysByUserID: scan: %w", err)
		}
		k.CreatedAt = time.Unix(createdAt, 0).UTC()
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("GetApiKeysByUserID: rows: %w", err)
	}
	return keys, nil
}

func (s *Sqlite) UpdateApiKeyLabel(ctx context.Context, opts db.UpdateApiKeyLabelOpts) error {
	res, err := s.conn(ctx).ExecContext(ctx,
		`UPDATE api_keys SET label = ? WHERE id = ? AND user_id = ?`,
		opts.Label, opts.ID, opts.UserID)
	if err != nil {
		return fmt.Errorf("UpdateApiKeyLabel: %w", err)
	}
	return requireRowAffected(res, "UpdateApiKeyLabel")
}

func (s *Sqlite) DeleteApiKey(ctx context.Context, userID, id int32) error {
	res, err := s.conn(ctx).ExecContext(ctx,
		`DELETE FROM api_keys WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("DeleteApiKey: %w", err)
	}
	return requireRowAffected(res, "DeleteApiKey")
}

func (s *Sqlite) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	err := s.conn(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

const apiKeyHashLength = 64

func isAPIKeyHash(s string) bool {
	if len(s) != apiKeyHashLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// hashLegacyAPIKeys converts pre-T51 plaintext API keys to SHA-256 hex hashes.
// It is idempotent: values already shaped like a 64-char hex digest are skipped.
func hashLegacyAPIKeys(ctx context.Context, db *sql.DB) error {
	type update struct {
		id   int32
		hash string
	}
	updates, err := func() (updates []update, err error) {
		rows, err := db.QueryContext(ctx, `SELECT id, key FROM api_keys`)
		if err != nil {
			return nil, fmt.Errorf("hashLegacyAPIKeys: query: %w", err)
		}
		defer closeRows(&err, rows, "hashLegacyAPIKeys")
		for rows.Next() {
			var id int32
			var key string
			if err := rows.Scan(&id, &key); err != nil {
				return nil, fmt.Errorf("hashLegacyAPIKeys: scan: %w", err)
			}
			if isAPIKeyHash(key) {
				continue
			}
			updates = append(updates, update{id: id, hash: hashAPIKey(key)})
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("hashLegacyAPIKeys: rows: %w", err)
		}
		return updates, nil
	}()
	if err != nil {
		return err
	}
	if len(updates) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("hashLegacyAPIKeys: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, u := range updates {
		if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET key = ? WHERE id = ?`, u.hash, u.id); err != nil {
			return fmt.Errorf("hashLegacyAPIKeys: update %d: %w", u.id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("hashLegacyAPIKeys: commit: %w", err)
	}
	return nil
}
