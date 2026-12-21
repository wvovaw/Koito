package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func testAPIKeyHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newUserTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func saveTestUser(t *testing.T, s *Sqlite, username, password string, role models.UserRole) *models.User {
	t.Helper()
	u, err := s.SaveUser(context.Background(), db.SaveUserOpts{
		Username: username,
		Password: password,
		Role:     role,
	})
	require.NoError(t, err)
	require.NotNil(t, u)
	return u
}

func TestValidateUsername(t *testing.T) {
	tests := []struct {
		name     string
		username string
		wantErr  bool
	}{
		{name: "single character", username: "a"},
		{name: "max length 32", username: strings.Repeat("a", 32)},
		{name: "all allowed characters", username: "User_01.-"},
		{name: "uppercase", username: "ALICE"},
		{name: "empty", username: "", wantErr: true},
		{name: "too long 33", username: strings.Repeat("a", 33), wantErr: true},
		{name: "space", username: "user name", wantErr: true},
		{name: "at sign", username: "user@name", wantErr: true},
		{name: "slash", username: "user/name", wantErr: true},
		{name: "non ascii", username: "имя", wantErr: true},
		{name: "trailing newline", username: "user\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateUsername(tt.username)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestValidateAndNormalizePassword(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "min length 8", input: "12345678", want: "12345678"},
		{name: "normal password", input: "correct horse", want: "correct horse"},
		{name: "eight multibyte runes", input: strings.Repeat("😀", 8), want: strings.Repeat("😀", 8)},
		{name: "max length 128", input: strings.Repeat("a", 128), want: strings.Repeat("a", 128)},
		{name: "truncates 129 to 128", input: strings.Repeat("a", 129), want: strings.Repeat("a", 128)},
		{name: "truncates 129 multibyte runes to 128", input: strings.Repeat("😀", 129), want: strings.Repeat("😀", 128)},
		{name: "empty", input: "", wantErr: true},
		{name: "seven characters", input: "1234567", wantErr: true},
		{name: "four multibyte runes are too short", input: strings.Repeat("😀", 4), wantErr: true},
		{name: "seven multibyte runes", input: strings.Repeat("é", 7), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateAndNormalizePassword(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.True(t, utf8.ValidString(got))
		})
	}
}

func TestGetUserByUsername(t *testing.T) {
	s := newUserTestDB(t)
	ctx := context.Background()

	t.Run("missing user returns nil", func(t *testing.T) {
		u, err := s.GetUserByUsername(ctx, "nobody")
		require.NoError(t, err)
		assert.Nil(t, u)
	})

	t.Run("finds case-insensitively", func(t *testing.T) {
		saved := saveTestUser(t, s, "Alice", "secret123", "")
		u, err := s.GetUserByUsername(ctx, "ALICE")
		require.NoError(t, err)
		require.NotNil(t, u)
		assert.Equal(t, saved.ID, u.ID)
		assert.Equal(t, "alice", u.Username)
		assert.Equal(t, models.UserRoleUser, u.Role)
		assert.NotEmpty(t, u.Password)
	})
}

func TestGetAdminUser(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		s := newUserTestDB(t)
		u, err := s.GetAdminUser(context.Background())
		require.NoError(t, err)
		assert.Nil(t, u)
	})

	t.Run("only regular users", func(t *testing.T) {
		s := newUserTestDB(t)
		saveTestUser(t, s, "alice", "secret123", models.UserRoleUser)
		u, err := s.GetAdminUser(context.Background())
		require.NoError(t, err)
		assert.Nil(t, u)
	})

	t.Run("admin present", func(t *testing.T) {
		s := newUserTestDB(t)
		saveTestUser(t, s, "alice", "secret123", models.UserRoleUser)
		admin := saveTestUser(t, s, "root", "secret123", models.UserRoleAdmin)
		u, err := s.GetAdminUser(context.Background())
		require.NoError(t, err)
		require.NotNil(t, u)
		assert.Equal(t, admin.ID, u.ID)
		assert.Equal(t, "root", u.Username)
		assert.Equal(t, models.UserRoleAdmin, u.Role)
	})
}

func TestSaveUser(t *testing.T) {
	ctx := context.Background()

	t.Run("hashes password lowercases username and defaults role", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "Alice", "secret123", "")

		assert.Positive(t, u.ID)
		assert.Equal(t, "alice", u.Username)
		assert.Equal(t, models.UserRoleUser, u.Role)
		assert.Nil(t, u.Password, "returned user must not expose the password hash")

		stored, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Equal(t, u.ID, stored.ID)
		assert.Equal(t, "alice", stored.Username)
		assert.Equal(t, models.UserRoleUser, stored.Role)
		assert.NotEqual(t, []byte("secret123"), stored.Password)
		assert.NoError(t, bcrypt.CompareHashAndPassword(stored.Password, []byte("secret123")))

		count, err := s.CountUsers(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
	})

	t.Run("stores admin role", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "root", "secret123", models.UserRoleAdmin)
		assert.Equal(t, models.UserRoleAdmin, u.Role)

		stored, err := s.GetUserByUsername(ctx, "root")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Equal(t, models.UserRoleAdmin, stored.Role)
	})

	t.Run("rejects invalid username", func(t *testing.T) {
		s := newUserTestDB(t)
		u, err := s.SaveUser(ctx, db.SaveUserOpts{Username: "bad name", Password: "secret123"})
		require.Error(t, err)
		assert.ErrorContains(t, err, "username")
		assert.Nil(t, u)
		count, err := s.CountUsers(ctx)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("rejects short password", func(t *testing.T) {
		s := newUserTestDB(t)
		u, err := s.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "short"})
		require.Error(t, err)
		assert.ErrorContains(t, err, "password")
		assert.Nil(t, u)
		count, err := s.CountUsers(ctx)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("rejects duplicate username", func(t *testing.T) {
		s := newUserTestDB(t)
		saveTestUser(t, s, "Alice", "secret123", "")
		_, err := s.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "secret456"})
		require.ErrorIs(t, err, db.ErrConflict)
		count, err := s.CountUsers(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
	})
}

func TestUpdateUser(t *testing.T) {
	ctx := context.Background()

	t.Run("requires user id", func(t *testing.T) {
		s := newUserTestDB(t)
		err := s.UpdateUser(ctx, db.UpdateUserOpts{Username: "bob", Password: "secret123"})
		require.Error(t, err)
		assert.ErrorContains(t, err, "user id is required")
	})

	t.Run("updates username", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		require.NoError(t, s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID, Username: "Bob.Smith"}))

		oldUser, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		assert.Nil(t, oldUser)

		updated, err := s.GetUserByUsername(ctx, "bob.smith")
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, u.ID, updated.ID)
		assert.Equal(t, "bob.smith", updated.Username)
		assert.NoError(t, bcrypt.CompareHashAndPassword(updated.Password, []byte("secret123")))
	})

	t.Run("updates password", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")
		before, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, before)

		require.NoError(t, s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID, Password: "newsecret456"}))

		after, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, after)
		assert.NotEqual(t, before.Password, after.Password)
		assert.Error(t, bcrypt.CompareHashAndPassword(after.Password, []byte("secret123")))
		assert.NoError(t, bcrypt.CompareHashAndPassword(after.Password, []byte("newsecret456")))
	})

	t.Run("updates username and password together", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		require.NoError(t, s.UpdateUser(ctx, db.UpdateUserOpts{
			ID:       u.ID,
			Username: "Bob",
			Password: "newsecret456",
		}))

		updated, err := s.GetUserByUsername(ctx, "bob")
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, u.ID, updated.ID)
		assert.NoError(t, bcrypt.CompareHashAndPassword(updated.Password, []byte("newsecret456")))
	})

	t.Run("no-op with id only", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		require.NoError(t, s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID}))

		stored, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.NoError(t, bcrypt.CompareHashAndPassword(stored.Password, []byte("secret123")))
	})

	t.Run("rejects invalid username", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		err := s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID, Username: "bad name"})
		require.ErrorIs(t, err, db.ErrInvalidInput)
		assert.ErrorContains(t, err, "username")

		stored, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, stored)
	})

	t.Run("rejects short password without changing state", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		err := s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID, Password: "short"})
		require.ErrorIs(t, err, db.ErrInvalidInput)
		assert.ErrorContains(t, err, "password")

		stored, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.NoError(t, bcrypt.CompareHashAndPassword(stored.Password, []byte("secret123")))
	})

	t.Run("rolls back username when password is invalid", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		err := s.UpdateUser(ctx, db.UpdateUserOpts{ID: u.ID, Username: "bob", Password: "short"})
		require.Error(t, err)

		oldUser, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		assert.NotNil(t, oldUser, "username change must be rolled back")

		newUser, err := s.GetUserByUsername(ctx, "bob")
		require.NoError(t, err)
		assert.Nil(t, newUser)
	})

	t.Run("rejects duplicate username", func(t *testing.T) {
		s := newUserTestDB(t)
		saveTestUser(t, s, "alice", "secret123", "")
		bob := saveTestUser(t, s, "bob", "secret123", "")

		err := s.UpdateUser(ctx, db.UpdateUserOpts{ID: bob.ID, Username: "alice"})
		require.ErrorIs(t, err, db.ErrConflict)

		stored, err := s.GetUserByUsername(ctx, "bob")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Equal(t, bob.ID, stored.ID)
		assert.NoError(t, bcrypt.CompareHashAndPassword(stored.Password, []byte("secret123")))

		alice, err := s.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		require.NotNil(t, alice)
		assert.NoError(t, bcrypt.CompareHashAndPassword(alice.Password, []byte("secret123")))
	})

	t.Run("conflict rolls back username when password is also updated", func(t *testing.T) {
		s := newUserTestDB(t)
		saveTestUser(t, s, "alice", "secret123", "")
		bob := saveTestUser(t, s, "bob", "oldsecret123", "")

		err := s.UpdateUser(ctx, db.UpdateUserOpts{ID: bob.ID, Username: "alice", Password: "newsecret456"})
		require.ErrorIs(t, err, db.ErrConflict)

		stored, err := s.GetUserByUsername(ctx, "bob")
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.NoError(t, bcrypt.CompareHashAndPassword(stored.Password, []byte("oldsecret123")))
	})

	t.Run("missing user returns not found", func(t *testing.T) {
		s := newUserTestDB(t)
		require.ErrorIs(t, s.UpdateUser(ctx, db.UpdateUserOpts{
			ID:       999,
			Username: "nobody",
		}), db.ErrNotFound)
		require.ErrorIs(t, s.UpdateUser(ctx, db.UpdateUserOpts{ID: 999}), db.ErrNotFound)
	})
}

func TestIsUniqueConstraintError(t *testing.T) {
	assert.True(t, isUniqueConstraintError(errors.New("UNIQUE constraint failed: users.username")))
	assert.False(t, isUniqueConstraintError(errors.New("database is locked")))
}

func TestSaveApiKey(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	u := saveTestUser(t, s, "alice", "secret123", "")
	rawKey := "key-123"
	hash := testAPIKeyHash(rawKey)

	before := time.Now().Add(-2 * time.Second)
	key, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: hash, UserID: u.ID, Label: "laptop"})
	require.NoError(t, err)
	require.NotNil(t, key)
	after := time.Now().Add(2 * time.Second)

	assert.Positive(t, key.ID)
	assert.Empty(t, key.Key, "store must not echo stored hash/key")
	assert.Equal(t, u.ID, key.UserID)
	assert.Equal(t, "laptop", key.Label)
	assert.Equal(t, time.UTC, key.CreatedAt.Location())
	assert.False(t, key.CreatedAt.Before(before))
	assert.False(t, key.CreatedAt.After(after))

	var stored string
	require.NoError(t, s.QueryRow(`SELECT key FROM api_keys WHERE id = ?`, key.ID).Scan(&stored))
	assert.Equal(t, hash, stored)

	owner, err := s.GetUserByApiKey(ctx, hash)
	require.NoError(t, err)
	require.NotNil(t, owner)
	assert.Equal(t, u.ID, owner.ID)
	assert.Equal(t, "alice", owner.Username)

	rawOwner, err := s.GetUserByApiKey(ctx, rawKey)
	require.NoError(t, err)
	assert.Nil(t, rawOwner, "raw key must not match a hashed key row")

	missing, err := s.GetUserByApiKey(ctx, testAPIKeyHash("unknown-key"))
	require.NoError(t, err)
	assert.Nil(t, missing)

	_, err = s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: hash, UserID: u.ID, Label: "duplicate"})
	require.ErrorIs(t, err, db.ErrConflict)
}

func TestGetApiKeysByUserID(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	u := saveTestUser(t, s, "alice", "secret123", "")
	otherUser := saveTestUser(t, s, "bob", "secret123", "")

	first, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: testAPIKeyHash("key-1"), UserID: u.ID, Label: "one"})
	require.NoError(t, err)
	second, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: testAPIKeyHash("key-2"), UserID: u.ID, Label: "two"})
	require.NoError(t, err)
	foreign, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: testAPIKeyHash("foreign-key"), UserID: otherUser.ID, Label: "foreign"})
	require.NoError(t, err)

	keys, err := s.GetApiKeysByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, keys, 2)

	byID := make(map[int32]models.ApiKey, len(keys))
	for _, k := range keys {
		byID[k.ID] = k
	}
	require.Contains(t, byID, first.ID)
	require.Contains(t, byID, second.ID)
	assert.NotContains(t, byID, foreign.ID)
	assert.Empty(t, byID[first.ID].Key)
	assert.Equal(t, "one", byID[first.ID].Label)
	assert.Equal(t, u.ID, byID[first.ID].UserID)
	assert.Equal(t, first.CreatedAt, byID[first.ID].CreatedAt)
	assert.Empty(t, byID[second.ID].Key)
	assert.Equal(t, "two", byID[second.ID].Label)

	other, err := s.GetApiKeysByUserID(ctx, u.ID+1000)
	require.NoError(t, err)
	assert.Empty(t, other)

	otherKeys, err := s.GetApiKeysByUserID(ctx, otherUser.ID)
	require.NoError(t, err)
	require.Len(t, otherKeys, 1)
	assert.Equal(t, foreign.ID, otherKeys[0].ID)
	assert.Empty(t, otherKeys[0].Key)
}

func TestUpdateApiKeyLabel(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	u := saveTestUser(t, s, "alice", "secret123", "")
	otherUser := saveTestUser(t, s, "bob", "secret123", "")
	hash := testAPIKeyHash("key-123")
	key, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: hash, UserID: u.ID, Label: "old"})
	require.NoError(t, err)

	require.NoError(t, s.UpdateApiKeyLabel(ctx, db.UpdateApiKeyLabelOpts{
		UserID: u.ID,
		ID:     key.ID,
		Label:  "new label",
	}))

	keys, err := s.GetApiKeysByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, key.ID, keys[0].ID)
	assert.Equal(t, "new label", keys[0].Label)
	assert.Empty(t, keys[0].Key)

	err = s.UpdateApiKeyLabel(ctx, db.UpdateApiKeyLabelOpts{
		UserID: otherUser.ID,
		ID:     key.ID,
		Label:  "hijacked",
	})
	require.ErrorIs(t, err, db.ErrNotFound)

	keys, err = s.GetApiKeysByUserID(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "new label", keys[0].Label)

	err = s.UpdateApiKeyLabel(ctx, db.UpdateApiKeyLabelOpts{
		UserID: u.ID,
		ID:     key.ID + 1000,
		Label:  "missing",
	})
	require.ErrorIs(t, err, db.ErrNotFound)
}

func TestDeleteApiKey(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	u := saveTestUser(t, s, "alice", "secret123", "")
	otherUser := saveTestUser(t, s, "bob", "secret123", "")
	hash := testAPIKeyHash("key-123")
	key, err := s.SaveApiKey(ctx, db.SaveApiKeyOpts{Key: hash, UserID: u.ID, Label: "laptop"})
	require.NoError(t, err)

	err = s.DeleteApiKey(ctx, otherUser.ID, key.ID)
	require.ErrorIs(t, err, db.ErrNotFound)

	owner, err := s.GetUserByApiKey(ctx, hash)
	require.NoError(t, err)
	require.NotNil(t, owner)

	err = s.DeleteApiKey(ctx, u.ID, key.ID+1000)
	require.ErrorIs(t, err, db.ErrNotFound)

	require.NoError(t, s.DeleteApiKey(ctx, u.ID, key.ID))

	owner, err = s.GetUserByApiKey(ctx, hash)
	require.NoError(t, err)
	assert.Nil(t, owner)

	keys, err := s.GetApiKeysByUserID(ctx, u.ID)
	require.NoError(t, err)
	assert.Empty(t, keys)

	err = s.DeleteApiKey(ctx, u.ID, key.ID)
	require.ErrorIs(t, err, db.ErrNotFound)
}

func TestLegacyAPIKeyHashMigration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	store, err := New(dir)
	require.NoError(t, err)
	u := saveTestUser(t, store, "alice", "secret123", "")
	existingHash := testAPIKeyHash("existing-raw-key")
	require.NoError(t, store.Exec(
		`INSERT INTO api_keys (key, user_id, created_at, label) VALUES (?,?,?,?)`,
		"legacy-raw-key", u.ID, int64(1), "legacy",
	))
	require.NoError(t, store.Exec(
		`INSERT INTO api_keys (key, user_id, created_at, label) VALUES (?,?,?,?)`,
		existingHash, u.ID, int64(2), "already-hashed",
	))
	store.Close(ctx)

	store, err = New(dir)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(ctx) })

	var legacyStored string
	require.NoError(t, store.QueryRow(`SELECT key FROM api_keys WHERE label = 'legacy'`).Scan(&legacyStored))
	assert.Equal(t, testAPIKeyHash("legacy-raw-key"), legacyStored)
	assert.Len(t, legacyStored, 64)

	var existingStored string
	require.NoError(t, store.QueryRow(`SELECT key FROM api_keys WHERE label = 'already-hashed'`).Scan(&existingStored))
	assert.Equal(t, existingHash, existingStored, "already hashed keys must not be re-hashed")

	owner, err := store.GetUserByApiKey(ctx, legacyStored)
	require.NoError(t, err)
	require.NotNil(t, owner)
	assert.Equal(t, u.ID, owner.ID)

	rawOwner, err := store.GetUserByApiKey(ctx, "legacy-raw-key")
	require.NoError(t, err)
	assert.Nil(t, rawOwner)

	store.Close(ctx)
	store, err = New(dir)
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(ctx) })
	var afterReopen string
	require.NoError(t, store.QueryRow(`SELECT key FROM api_keys WHERE label = 'legacy'`).Scan(&afterReopen))
	assert.Equal(t, legacyStored, afterReopen, "migration must be idempotent across reopen")
}

func TestSaveSessionAndGetUserBySession(t *testing.T) {
	ctx := context.Background()

	t.Run("returns user for valid session", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")
		before := time.Now().Add(-2 * time.Second)
		expiresAt := time.Now().Add(time.Hour).Truncate(time.Second)

		sess, err := s.SaveSession(ctx, u.ID, expiresAt, false)
		require.NoError(t, err)
		require.NotNil(t, sess)
		after := time.Now().Add(2 * time.Second)

		assert.NotEqual(t, uuid.Nil, sess.ID)
		assert.Equal(t, u.ID, sess.UserID)
		assert.False(t, sess.Persistent)
		assert.True(t, sess.ExpiresAt.Equal(expiresAt))
		assert.Equal(t, time.UTC, sess.CreatedAt.Location())
		assert.False(t, sess.CreatedAt.Before(before))
		assert.False(t, sess.CreatedAt.After(after))

		got, err := s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, u.ID, got.ID)
		assert.Equal(t, "alice", got.Username)
		assert.Equal(t, models.UserRoleUser, got.Role)
		assert.NoError(t, bcrypt.CompareHashAndPassword(got.Password, []byte("secret123")))
	})

	t.Run("unknown session returns nil", func(t *testing.T) {
		s := newUserTestDB(t)
		got, err := s.GetUserBySession(ctx, uuid.New())
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("expired session returns nil", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		sess, err := s.SaveSession(ctx, u.ID, time.Now().Add(-time.Hour), false)
		require.NoError(t, err)

		got, err := s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})

	t.Run("persistent flag is stored", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		sess, err := s.SaveSession(ctx, u.ID, time.Now().Add(time.Hour), true)
		require.NoError(t, err)
		assert.True(t, sess.Persistent)

		var persistent int
		require.NoError(t, s.QueryRow(`SELECT persistent FROM sessions WHERE id = ?`, sess.ID.String()).Scan(&persistent))
		assert.Equal(t, 1, persistent)

		got, err := s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, u.ID, got.ID)
	})
}

func TestRefreshSession(t *testing.T) {
	ctx := context.Background()

	t.Run("persistent session is refreshed", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		sess, err := s.SaveSession(ctx, u.ID, time.Now().Add(-time.Hour), true)
		require.NoError(t, err)
		got, err := s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		require.Nil(t, got, "expired session must not authenticate")

		newExpiry := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
		require.NoError(t, s.RefreshSession(ctx, sess.ID, newExpiry))

		var storedExpiry int64
		require.NoError(t, s.QueryRow(`SELECT expires_at FROM sessions WHERE id = ?`, sess.ID.String()).Scan(&storedExpiry))
		assert.Equal(t, newExpiry.Unix(), storedExpiry)

		got, err = s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, u.ID, got.ID)
	})

	t.Run("non-persistent session is not refreshed", func(t *testing.T) {
		s := newUserTestDB(t)
		u := saveTestUser(t, s, "alice", "secret123", "")

		expiresAt := time.Now().Add(-time.Hour).Truncate(time.Second)
		sess, err := s.SaveSession(ctx, u.ID, expiresAt, false)
		require.NoError(t, err)

		require.NoError(t, s.RefreshSession(ctx, sess.ID, time.Now().Add(30*24*time.Hour)))

		var storedExpiry int64
		var persistent int
		require.NoError(t, s.QueryRow(`SELECT expires_at, persistent FROM sessions WHERE id = ?`, sess.ID.String()).Scan(&storedExpiry, &persistent))
		assert.Equal(t, expiresAt.Unix(), storedExpiry)
		assert.Zero(t, persistent)

		got, err := s.GetUserBySession(ctx, sess.ID)
		require.NoError(t, err)
		assert.Nil(t, got, "expired non-persistent session must not authenticate after refresh")
	})
}

func TestSessionOwnership(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	alice := saveTestUser(t, s, "alice", "secret123", "")
	bob := saveTestUser(t, s, "bob", "secret123", "")

	aliceSession, err := s.SaveSession(ctx, alice.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	bobSession, err := s.SaveSession(ctx, bob.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)

	gotAlice, err := s.GetUserBySession(ctx, aliceSession.ID)
	require.NoError(t, err)
	require.NotNil(t, gotAlice)
	assert.Equal(t, alice.ID, gotAlice.ID)

	gotBob, err := s.GetUserBySession(ctx, bobSession.ID)
	require.NoError(t, err)
	require.NotNil(t, gotBob)
	assert.Equal(t, bob.ID, gotBob.ID)

	// Deleting one user's session must not invalidate another user's session.
	require.NoError(t, s.DeleteSession(ctx, aliceSession.ID))
	gotAlice, err = s.GetUserBySession(ctx, aliceSession.ID)
	require.NoError(t, err)
	assert.Nil(t, gotAlice)

	gotBob, err = s.GetUserBySession(ctx, bobSession.ID)
	require.NoError(t, err)
	require.NotNil(t, gotBob)
	assert.Equal(t, bob.ID, gotBob.ID)
}

func TestDeleteSession(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	u := saveTestUser(t, s, "alice", "secret123", "")
	sess, err := s.SaveSession(ctx, u.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)

	require.NoError(t, s.DeleteSession(ctx, sess.ID))

	got, err := s.GetUserBySession(ctx, sess.ID)
	require.NoError(t, err)
	assert.Nil(t, got)

	count, err := s.Count(`SELECT COUNT(*) FROM sessions WHERE id = ?`, sess.ID.String())
	require.NoError(t, err)
	assert.Zero(t, count)

	require.ErrorIs(t, s.DeleteSession(ctx, sess.ID), db.ErrNotFound)
}
