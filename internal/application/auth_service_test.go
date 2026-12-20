package application_test

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type authFakeClock struct {
	now time.Time
}

func (c *authFakeClock) Now() time.Time { return c.now }

type authFakeRepo struct {
	ports.AuthRepository

	usersByName map[string]*models.User
	usersByID   map[int32]*models.User
	usersByHash map[string]*models.User

	sessions map[uuid.UUID]*models.Session

	keys       map[int32]models.ApiKey
	keyHashes  map[int32]string
	nextKeyID  int32
	lastKey    string
	lastUpdate db.UpdateUserOpts

	sessionLookups []uuid.UUID
	apiKeyLookups  []string
	refreshCalls   int

	getUserErr       error
	saveSessionErr   error
	nilSession       bool
	deleteSessionErr error
	getSessionErr    error
	refreshErr       error
	updateUserErr    error
	saveKeyErr       error
	nilSavedKey      bool
	listKeysErr      error
	updateKeyErr     error
	deleteKeyErr     error

	now func() time.Time
}

func newAuthFakeRepo(now func() time.Time) *authFakeRepo {
	return &authFakeRepo{
		usersByName: map[string]*models.User{},
		usersByID:   map[int32]*models.User{},
		usersByHash: map[string]*models.User{},
		sessions:    map[uuid.UUID]*models.Session{},
		keys:        map[int32]models.ApiKey{},
		keyHashes:   map[int32]string{},
		nextKeyID:   1,
		now:         now,
	}
}

func (r *authFakeRepo) addUser(t *testing.T, id int32, username, password string) *models.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	user := &models.User{ID: id, Username: username, Role: models.UserRoleUser, Password: hash}
	r.usersByName[strings.ToLower(username)] = user
	r.usersByID[id] = user
	return user
}

func (r *authFakeRepo) GetUserByUsername(_ context.Context, username string) (*models.User, error) {
	if r.getUserErr != nil {
		return nil, r.getUserErr
	}
	return r.usersByName[strings.ToLower(username)], nil
}

func (r *authFakeRepo) GetUserByApiKey(_ context.Context, keyHash string) (*models.User, error) {
	r.apiKeyLookups = append(r.apiKeyLookups, keyHash)
	if r.getUserErr != nil {
		return nil, r.getUserErr
	}
	return r.usersByHash[keyHash], nil
}

func (r *authFakeRepo) SaveSession(_ context.Context, userID int32, expiresAt time.Time, persistent bool) (*models.Session, error) {
	if r.saveSessionErr != nil {
		return nil, r.saveSessionErr
	}
	if r.nilSession {
		return nil, nil
	}
	session := &models.Session{
		ID:         uuid.New(),
		UserID:     userID,
		CreatedAt:  r.now(),
		ExpiresAt:  expiresAt,
		Persistent: persistent,
	}
	r.sessions[session.ID] = session
	copied := *session
	return &copied, nil
}

func (r *authFakeRepo) GetUserBySession(_ context.Context, sessionID uuid.UUID) (*models.User, error) {
	r.sessionLookups = append(r.sessionLookups, sessionID)
	if r.getSessionErr != nil {
		return nil, r.getSessionErr
	}
	session, ok := r.sessions[sessionID]
	if !ok || session.ExpiresAt.Unix() <= r.now().Unix() {
		return nil, nil
	}
	return r.usersByID[session.UserID], nil
}

func (r *authFakeRepo) RefreshSession(_ context.Context, sessionID uuid.UUID, expiresAt time.Time) error {
	r.refreshCalls++
	if r.refreshErr != nil {
		return r.refreshErr
	}
	if session, ok := r.sessions[sessionID]; ok && session.Persistent {
		session.ExpiresAt = expiresAt
	}
	return nil
}

func (r *authFakeRepo) DeleteSession(_ context.Context, sessionID uuid.UUID) error {
	if r.deleteSessionErr != nil {
		return r.deleteSessionErr
	}
	delete(r.sessions, sessionID)
	return nil
}

func (r *authFakeRepo) UpdateUser(_ context.Context, opts db.UpdateUserOpts) error {
	r.lastUpdate = opts
	return r.updateUserErr
}

func (r *authFakeRepo) SaveApiKey(_ context.Context, opts db.SaveApiKeyOpts) (*models.ApiKey, error) {
	if r.saveKeyErr != nil {
		return nil, r.saveKeyErr
	}
	r.lastKey = opts.Key
	if r.nilSavedKey {
		return nil, nil
	}
	id := r.nextKeyID
	r.nextKeyID++
	meta := models.ApiKey{ID: id, Label: opts.Label, UserID: opts.UserID, CreatedAt: r.now()}
	r.keys[id] = meta
	r.keyHashes[id] = opts.Key
	if user, ok := r.usersByID[opts.UserID]; ok {
		r.usersByHash[opts.Key] = user
	}
	return &meta, nil
}

func (r *authFakeRepo) GetApiKeysByUserID(_ context.Context, userID int32) ([]models.ApiKey, error) {
	if r.listKeysErr != nil {
		return nil, r.listKeysErr
	}
	ids := make([]int, 0, len(r.keys))
	for id, key := range r.keys {
		if key.UserID == userID {
			ids = append(ids, int(id))
		}
	}
	sort.Ints(ids)
	var out []models.ApiKey
	for _, id := range ids {
		key := r.keys[int32(id)]
		// Simulate a repository leaking the stored hash; the service must clear it.
		key.Key = r.keyHashes[int32(id)]
		out = append(out, key)
	}
	return out, nil
}

func (r *authFakeRepo) UpdateApiKeyLabel(_ context.Context, opts db.UpdateApiKeyLabelOpts) error {
	if r.updateKeyErr != nil {
		return r.updateKeyErr
	}
	key, ok := r.keys[opts.ID]
	if !ok || key.UserID != opts.UserID {
		return db.ErrNotFound
	}
	key.Label = opts.Label
	r.keys[opts.ID] = key
	return nil
}

func (r *authFakeRepo) DeleteApiKey(_ context.Context, userID, id int32) error {
	if r.deleteKeyErr != nil {
		return r.deleteKeyErr
	}
	key, ok := r.keys[id]
	if !ok || key.UserID != userID {
		return db.ErrNotFound
	}
	delete(r.keys, id)
	delete(r.keyHashes, id)
	return nil
}

func newTestAuthService(repo *authFakeRepo, clock *authFakeClock) *application.AuthService {
	return application.NewAuthService(application.AuthDeps{Repository: repo, Clock: clock})
}

func TestHashAPIKey(t *testing.T) {
	assert.Equal(t, "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", application.HashAPIKey("test"))
	assert.Len(t, application.HashAPIKey("test"), 64)
}

func TestAuthServiceLogin(t *testing.T) {
	ctx := context.Background()
	fixed := time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC)

	t.Run("non-persistent session lasts 24 hours", func(t *testing.T) {
		clock := &authFakeClock{now: fixed}
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 1, "alice", "password123")
		svc := newTestAuthService(repo, clock)

		res, err := svc.Login(ctx, "Alice", "password123", false)
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Same(t, user, res.User)
		assert.NotNil(t, res.Session)
		assert.False(t, res.Session.Persistent)
		assert.Equal(t, fixed.Add(24*time.Hour), res.ExpiresAt)
		assert.Equal(t, fixed.Add(24*time.Hour), res.Session.ExpiresAt)
		require.Contains(t, repo.sessions, res.Session.ID)
	})

	t.Run("remember me creates persistent 30-day session", func(t *testing.T) {
		clock := &authFakeClock{now: fixed}
		repo := newAuthFakeRepo(clock.Now)
		repo.addUser(t, 1, "alice", "password123")
		svc := newTestAuthService(repo, clock)

		res, err := svc.Login(ctx, "alice", "password123", true)
		require.NoError(t, err)
		assert.True(t, res.Session.Persistent)
		assert.Equal(t, fixed.Add(30*24*time.Hour), res.ExpiresAt)
	})

	t.Run("unknown user and wrong password are invalid credentials", func(t *testing.T) {
		clock := &authFakeClock{now: fixed}
		repo := newAuthFakeRepo(clock.Now)
		repo.addUser(t, 1, "alice", "password123")
		svc := newTestAuthService(repo, clock)

		_, err := svc.Login(ctx, "nobody", "password123", false)
		require.ErrorIs(t, err, application.ErrInvalidCredentials)
		_, err = svc.Login(ctx, "alice", "wrongpassword", false)
		require.ErrorIs(t, err, application.ErrInvalidCredentials)
		assert.Empty(t, repo.sessions)
	})

	t.Run("repository errors are propagated", func(t *testing.T) {
		clock := &authFakeClock{now: fixed}
		repo := newAuthFakeRepo(clock.Now)
		repo.addUser(t, 1, "alice", "password123")
		svc := newTestAuthService(repo, clock)

		repo.getUserErr = errors.New("db down")
		_, err := svc.Login(ctx, "alice", "password123", false)
		require.Error(t, err)
		assert.NotErrorIs(t, err, application.ErrInvalidCredentials)

		repo.getUserErr = nil
		repo.saveSessionErr = errors.New("write failed")
		_, err = svc.Login(ctx, "alice", "password123", false)
		require.Error(t, err)
		assert.Empty(t, repo.sessions)
	})

	t.Run("repository returning nil session is an error", func(t *testing.T) {
		clock := &authFakeClock{now: fixed}
		repo := newAuthFakeRepo(clock.Now)
		repo.addUser(t, 1, "alice", "password123")
		repo.nilSession = true
		svc := newTestAuthService(repo, clock)

		res, err := svc.Login(ctx, "alice", "password123", false)
		require.Error(t, err)
		assert.Nil(t, res)
	})
}

func TestAuthServiceLogout(t *testing.T) {
	ctx := context.Background()
	clock := &authFakeClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	repo := newAuthFakeRepo(clock.Now)
	user := repo.addUser(t, 1, "alice", "password123")
	session, err := repo.SaveSession(ctx, user.ID, clock.Now().Add(time.Hour), false)
	require.NoError(t, err)
	svc := newTestAuthService(repo, clock)

	require.NoError(t, svc.Logout(ctx, session.ID))
	assert.NotContains(t, repo.sessions, session.ID)

	repo.deleteSessionErr = errors.New("delete failed")
	require.Error(t, svc.Logout(ctx, session.ID))
}

func TestAuthServiceValidateSession(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("persistent session is renewed for 30 days from clock", func(t *testing.T) {
		clock := &authFakeClock{now: now}
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 1, "alice", "password123")
		session, err := repo.SaveSession(ctx, user.ID, now.Add(24*time.Hour), true)
		require.NoError(t, err)
		svc := newTestAuthService(repo, clock)

		got, err := svc.AuthenticateSession(ctx, session.ID.String())
		require.NoError(t, err)
		assert.Same(t, user, got)
		assert.Equal(t, now.Add(30*24*time.Hour), repo.sessions[session.ID].ExpiresAt)
		assert.Equal(t, 1, repo.refreshCalls)
	})

	t.Run("non-persistent session is not extended", func(t *testing.T) {
		clock := &authFakeClock{now: now}
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 1, "alice", "password123")
		originalExpiry := now.Add(24 * time.Hour)
		session, err := repo.SaveSession(ctx, user.ID, originalExpiry, false)
		require.NoError(t, err)
		svc := newTestAuthService(repo, clock)

		got, err := svc.AuthenticateSession(ctx, session.ID.String())
		require.NoError(t, err)
		assert.Same(t, user, got)
		assert.Equal(t, originalExpiry, repo.sessions[session.ID].ExpiresAt)
	})

	t.Run("malformed cookie does not query repository", func(t *testing.T) {
		clock := &authFakeClock{now: now}
		repo := newAuthFakeRepo(clock.Now)
		svc := newTestAuthService(repo, clock)

		_, err := svc.AuthenticateSession(ctx, "not-a-uuid")
		require.ErrorIs(t, err, application.ErrUnauthorized)
		assert.Empty(t, repo.sessionLookups)
	})

	t.Run("unknown and expired sessions are unauthorized", func(t *testing.T) {
		clock := &authFakeClock{now: now}
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 1, "alice", "password123")
		expired, err := repo.SaveSession(ctx, user.ID, now.Add(-time.Hour), false)
		require.NoError(t, err)
		svc := newTestAuthService(repo, clock)

		_, err = svc.ValidateSession(ctx, uuid.New())
		require.ErrorIs(t, err, application.ErrUnauthorized)
		_, err = svc.ValidateSession(ctx, expired.ID)
		require.ErrorIs(t, err, application.ErrUnauthorized)
	})

	t.Run("repository and refresh errors", func(t *testing.T) {
		clock := &authFakeClock{now: now}
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 1, "alice", "password123")
		session, err := repo.SaveSession(ctx, user.ID, now.Add(time.Hour), true)
		require.NoError(t, err)
		svc := newTestAuthService(repo, clock)

		repo.refreshErr = errors.New("refresh failed")
		got, err := svc.ValidateSession(ctx, session.ID)
		require.NoError(t, err)
		assert.Same(t, user, got)

		repo.getSessionErr = errors.New("db down")
		_, err = svc.ValidateSession(ctx, session.ID)
		require.Error(t, err)
		assert.NotErrorIs(t, err, application.ErrUnauthorized)
	})
}

func TestAuthServiceValidateAPIKey(t *testing.T) {
	ctx := context.Background()
	clock := &authFakeClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}

	newRepo := func(t *testing.T) (*authFakeRepo, *application.AuthService, *models.User) {
		t.Helper()
		repo := newAuthFakeRepo(clock.Now)
		user := repo.addUser(t, 2, "bob", "password123")
		repo.usersByHash[application.HashAPIKey("raw-secret-key")] = user
		return repo, newTestAuthService(repo, clock), user
	}

	t.Run("hashes the raw token before repository lookup", func(t *testing.T) {
		repo, svc, user := newRepo(t)
		got, err := svc.AuthenticateAPIKey(ctx, "Token raw-secret-key")
		require.NoError(t, err)
		assert.Same(t, user, got)
		require.Equal(t, []string{application.HashAPIKey("raw-secret-key")}, repo.apiKeyLookups)
		assert.NotEqual(t, "raw-secret-key", repo.apiKeyLookups[0])
		assert.Len(t, repo.apiKeyLookups[0], 64)
	})

	t.Run("token prefix is case insensitive and trims token", func(t *testing.T) {
		repo, svc, user := newRepo(t)
		for _, header := range []string{"token raw-secret-key", "ToKeN   raw-secret-key  "} {
			repo.apiKeyLookups = nil
			got, err := svc.AuthenticateAPIKey(ctx, header)
			require.NoError(t, err)
			assert.Same(t, user, got)
			assert.Equal(t, []string{application.HashAPIKey("raw-secret-key")}, repo.apiKeyLookups)
		}
	})

	t.Run("invalid headers are rejected without lookup", func(t *testing.T) {
		repo, svc, _ := newRepo(t)
		for _, header := range []string{"", "Bearer raw-secret-key", "Token ", "Token    "} {
			_, err := svc.AuthenticateAPIKey(ctx, header)
			require.ErrorIs(t, err, application.ErrUnauthorized)
		}
		_, err := svc.ValidateAPIKey(ctx, "")
		require.ErrorIs(t, err, application.ErrUnauthorized)
		assert.Empty(t, repo.apiKeyLookups)
	})

	t.Run("unknown key is unauthorized and store errors propagate", func(t *testing.T) {
		repo, svc, _ := newRepo(t)
		_, err := svc.ValidateAPIKey(ctx, "unknown-key")
		require.ErrorIs(t, err, application.ErrUnauthorized)
		assert.Equal(t, []string{application.HashAPIKey("unknown-key")}, repo.apiKeyLookups)

		repo.getUserErr = errors.New("db down")
		_, err = svc.ValidateAPIKey(ctx, "raw-secret-key")
		require.Error(t, err)
		assert.NotErrorIs(t, err, application.ErrUnauthorized)
	})
}

func TestAuthServiceAPIKeys(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := &authFakeClock{now: now}
	repo := newAuthFakeRepo(clock.Now)
	alice := repo.addUser(t, 1, "alice", "password123")
	bob := repo.addUser(t, 2, "bob", "password123")
	svc := newTestAuthService(repo, clock)

	t.Run("create returns raw key once and stores only its SHA-256 hash", func(t *testing.T) {
		created, err := svc.CreateAPIKey(ctx, alice.ID, "laptop")
		require.NoError(t, err)
		require.NotNil(t, created)
		assert.Positive(t, created.ID)
		assert.Equal(t, "laptop", created.Label)
		assert.Equal(t, alice.ID, created.UserID)
		assert.Equal(t, now, created.CreatedAt)
		assert.Regexp(t, regexp.MustCompile(`^[0-9A-Za-z-]{48}$`), created.Key)
		assert.Equal(t, application.HashAPIKey(created.Key), repo.lastKey)
		assert.NotEqual(t, created.Key, repo.lastKey)
		assert.Equal(t, repo.lastKey, repo.keyHashes[created.ID])
		assert.NotEqual(t, created.Key, repo.keyHashes[created.ID])

		created2, err := svc.CreateAPIKey(ctx, alice.ID, "desktop")
		require.NoError(t, err)
		assert.NotEqual(t, created.Key, created2.Key)
	})

	t.Run("create rejects empty label and propagates store errors", func(t *testing.T) {
		before := repo.nextKeyID
		_, err := svc.CreateAPIKey(ctx, alice.ID, "")
		require.ErrorIs(t, err, application.ErrInvalidInput)
		assert.Equal(t, before, repo.nextKeyID)

		repo.saveKeyErr = errors.New("save failed")
		_, err = svc.CreateAPIKey(ctx, alice.ID, "laptop")
		require.Error(t, err)
		repo.saveKeyErr = nil
	})

	t.Run("create tolerates nil saved metadata", func(t *testing.T) {
		repo.nilSavedKey = true
		saved, err := svc.CreateAPIKey(ctx, bob.ID, "temp")
		repo.nilSavedKey = false
		require.NoError(t, err)
		require.NotNil(t, saved)
		assert.Equal(t, bob.ID, saved.UserID)
		assert.Equal(t, "temp", saved.Label)
		assert.Len(t, saved.Key, 48)
	})

	t.Run("list returns metadata only and never exposes key or hash", func(t *testing.T) {
		keys, err := svc.ListAPIKeys(ctx, alice.ID)
		require.NoError(t, err)
		require.Len(t, keys, 2)
		for _, key := range keys {
			assert.Empty(t, key.Key)
			assert.Equal(t, alice.ID, key.UserID)
			assert.NotEmpty(t, key.Label)
		}

		empty, err := svc.ListAPIKeys(ctx, bob.ID)
		require.NoError(t, err)
		assert.NotNil(t, empty)
		assert.Empty(t, empty)

		repo.listKeysErr = errors.New("list failed")
		_, err = svc.ListAPIKeys(ctx, alice.ID)
		require.Error(t, err)
		repo.listKeysErr = nil
	})

	t.Run("update and delete are scoped to owner", func(t *testing.T) {
		keys, err := svc.ListAPIKeys(ctx, alice.ID)
		require.NoError(t, err)
		require.Len(t, keys, 2)
		keyID := keys[0].ID

		require.ErrorIs(t, svc.UpdateAPIKeyLabel(ctx, alice.ID, keyID, ""), application.ErrInvalidInput)
		require.NoError(t, svc.UpdateAPIKeyLabel(ctx, alice.ID, keyID, "renamed"))
		assert.Equal(t, "renamed", repo.keys[keyID].Label)

		require.ErrorIs(t, svc.UpdateAPIKeyLabel(ctx, bob.ID, keyID, "hijacked"), application.ErrNotFound)
		require.ErrorIs(t, svc.UpdateAPIKeyLabel(ctx, alice.ID, keyID+1000, "missing"), application.ErrNotFound)
		require.ErrorIs(t, svc.DeleteAPIKey(ctx, bob.ID, keyID), application.ErrNotFound)
		require.ErrorIs(t, svc.DeleteAPIKey(ctx, alice.ID, keyID+1000), application.ErrNotFound)

		require.NoError(t, svc.DeleteAPIKey(ctx, alice.ID, keyID))
		assert.NotContains(t, repo.keys, keyID)

		repo.updateKeyErr = errors.New("update failed")
		require.Error(t, svc.UpdateAPIKeyLabel(ctx, alice.ID, keys[1].ID, "x"))
		repo.updateKeyErr = nil
		repo.deleteKeyErr = errors.New("delete failed")
		require.Error(t, svc.DeleteAPIKey(ctx, alice.ID, keys[1].ID))
		repo.deleteKeyErr = nil
	})
}

func TestAuthServiceUpdateUser(t *testing.T) {
	ctx := context.Background()
	clock := &authFakeClock{now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	repo := newAuthFakeRepo(clock.Now)
	svc := newTestAuthService(repo, clock)

	t.Run("maps username and password pointers to repository options", func(t *testing.T) {
		username := "newalice"
		password := "newpassword123"
		require.NoError(t, svc.UpdateUser(ctx, 7, &username, &password))
		assert.Equal(t, db.UpdateUserOpts{ID: 7, Username: "newalice", Password: "newpassword123"}, repo.lastUpdate)
	})

	t.Run("no changes is invalid input", func(t *testing.T) {
		repo.lastUpdate = db.UpdateUserOpts{}
		err := svc.UpdateUser(ctx, 7, nil, nil)
		require.ErrorIs(t, err, application.ErrInvalidInput)
		assert.Equal(t, db.UpdateUserOpts{}, repo.lastUpdate)
	})

	t.Run("repository validation and conflict errors stay typed", func(t *testing.T) {
		username := "bad"
		repo.updateUserErr = db.ErrInvalidInput
		require.ErrorIs(t, svc.UpdateUser(ctx, 7, &username, nil), application.ErrInvalidInput)
		repo.updateUserErr = db.ErrConflict
		require.ErrorIs(t, svc.UpdateUser(ctx, 7, &username, nil), application.ErrConflict)
		repo.updateUserErr = errors.New("boom")
		err := svc.UpdateUser(ctx, 7, &username, nil)
		require.Error(t, err)
		assert.NotErrorIs(t, err, application.ErrInvalidInput)
	})
}
