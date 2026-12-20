package middleware_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
)

func TestMain(m *testing.M) {
	if err := cfg.Load(func(string) string { return "" }, "test"); err != nil {
		fmt.Fprintf(os.Stderr, "cfg.Load: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type refreshCall struct {
	sessionID uuid.UUID
	expiresAt time.Time
}

type fakeAuthUserStore struct {
	db.UserStore
	userBySession map[uuid.UUID]*models.User
	userByAPIKey  map[string]*models.User

	sessionErr error
	apiKeyErr  error
	refreshErr error

	sessionCalls int
	apiKeyCalls  []string
	refreshCalls []refreshCall
}

func (s *fakeAuthUserStore) GetUserBySession(_ context.Context, sessionID uuid.UUID) (*models.User, error) {
	s.sessionCalls++
	if s.sessionErr != nil {
		return nil, s.sessionErr
	}
	return s.userBySession[sessionID], nil
}

func (s *fakeAuthUserStore) GetUserByApiKey(_ context.Context, key string) (*models.User, error) {
	s.apiKeyCalls = append(s.apiKeyCalls, key)
	if s.apiKeyErr != nil {
		return nil, s.apiKeyErr
	}
	return s.userByAPIKey[key], nil
}

func (s *fakeAuthUserStore) RefreshSession(_ context.Context, sessionID uuid.UUID, expiresAt time.Time) error {
	s.refreshCalls = append(s.refreshCalls, refreshCall{sessionID: sessionID, expiresAt: expiresAt})
	return s.refreshErr
}

type nextRecorder struct {
	called bool
	user   *models.User
}

func (n *nextRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n.called = true
	n.user = middleware.GetUserFromContext(r.Context())
	w.WriteHeader(http.StatusOK)
}

func newAuthRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	nop := zerolog.Nop()
	return logger.Inject(req, &nop)
}

func serveAuth(store db.UserStore, mode middleware.AuthMode, req *http.Request) (*httptest.ResponseRecorder, *nextRecorder) {
	rec := httptest.NewRecorder()
	next := &nextRecorder{}
	middleware.Authenticate(store, mode)(next).ServeHTTP(rec, req)
	return rec, next
}

func setLoginGate(t *testing.T, enabled bool) {
	t.Helper()
	cfg.SetLoginGate(enabled)
	t.Cleanup(func() {
		cfg.SetLoginGate(false)
	})
}

func TestAuthenticate_SessionCookie(t *testing.T) {
	t.Run("valid session cookie authenticates and refreshes session", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		sid := uuid.New()
		store := &fakeAuthUserStore{userBySession: map[uuid.UUID]*models.User{sid: user}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sid.String()})

		rec, next := serveAuth(store, middleware.AuthModeSessionCookie, req)

		must.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(user, next.user)
		is.Equal(1, store.sessionCalls)
		must.Len(store.refreshCalls, 1)
		is.Equal(sid, store.refreshCalls[0].sessionID)
		is.WithinDuration(time.Now().Add(30*24*time.Hour), store.refreshCalls[0].expiresAt, time.Minute)
	})

	t.Run("missing cookie returns 401 without calling next", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		rec, next := serveAuth(store, middleware.AuthModeSessionCookie, newAuthRequest(http.MethodGet, "/protected"))

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Zero(store.sessionCalls)
		is.Empty(store.refreshCalls)
	})

	t.Run("malformed uuid cookie returns 401 without querying store", func(t *testing.T) {
		cases := []struct {
			name  string
			value string
		}{
			{name: "not a uuid", value: "not-a-uuid"},
			{name: "empty value", value: ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				is := assert.New(t)
				store := &fakeAuthUserStore{}

				req := newAuthRequest(http.MethodGet, "/protected")
				req.AddCookie(&http.Cookie{Name: "koito_session", Value: tc.value})

				rec, next := serveAuth(store, middleware.AuthModeSessionCookie, req)

				is.Equal(http.StatusUnauthorized, rec.Code)
				is.False(next.called)
				is.Zero(store.sessionCalls)
				is.Empty(store.refreshCalls)
			})
		}
	})

	t.Run("unknown session returns 401 without refreshing", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: uuid.New().String()})

		rec, next := serveAuth(store, middleware.AuthModeSessionCookie, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Equal(1, store.sessionCalls)
		is.Empty(store.refreshCalls)
	})

	t.Run("store session lookup error returns 401", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{sessionErr: errors.New("database unavailable")}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: uuid.New().String()})

		rec, next := serveAuth(store, middleware.AuthModeSessionCookie, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Equal(1, store.sessionCalls)
		is.Empty(store.refreshCalls)
	})

	t.Run("refresh session error does not prevent authentication", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		sid := uuid.New()
		store := &fakeAuthUserStore{
			userBySession: map[uuid.UUID]*models.User{sid: user},
			refreshErr:    errors.New("refresh failed"),
		}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sid.String()})

		rec, next := serveAuth(store, middleware.AuthModeSessionCookie, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(user, next.user)
		must.Len(store.refreshCalls, 1)
	})
}

func TestAuthenticate_APIKey(t *testing.T) {
	t.Run("missing authorization header returns 401 without querying store", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		rec, next := serveAuth(store, middleware.AuthModeAPIKey, newAuthRequest(http.MethodGet, "/protected"))

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Empty(store.apiKeyCalls)
	})

	t.Run("valid token header authenticates", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		user := &models.User{ID: 2, Username: "bob", Role: models.UserRoleAdmin}
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": user}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(user, next.user)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
	})

	t.Run("token prefix is case insensitive", func(t *testing.T) {
		user := &models.User{ID: 2, Username: "bob", Role: models.UserRoleAdmin}
		cases := []struct {
			name   string
			header string
		}{
			{name: "lowercase token", header: "token valid-key"},
			{name: "mixed case token", header: "ToKeN valid-key"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				is := assert.New(t)
				must := require.New(t)

				store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": user}}
				req := newAuthRequest(http.MethodGet, "/protected")
				req.Header.Set("Authorization", tc.header)

				rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

				is.Equal(http.StatusOK, rec.Code)
				must.True(next.called)
				is.Same(user, next.user)
				is.Equal([]string{"valid-key"}, store.apiKeyCalls)
			})
		}
	})

	t.Run("bearer scheme is rejected without querying store", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": {ID: 1, Username: "alice"}}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Bearer valid-key")

		rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Empty(store.apiKeyCalls)
	})

	t.Run("empty or whitespace token returns 401", func(t *testing.T) {
		cases := []struct {
			name   string
			header string
		}{
			{name: "empty token", header: "Token "},
			{name: "whitespace token", header: "Token    "},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				is := assert.New(t)
				store := &fakeAuthUserStore{}

				req := newAuthRequest(http.MethodGet, "/protected")
				req.Header.Set("Authorization", tc.header)

				rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

				is.Equal(http.StatusUnauthorized, rec.Code)
				is.False(next.called)
				is.Equal([]string{""}, store.apiKeyCalls)
			})
		}
	})

	t.Run("unknown api key returns 401", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token unknown-key")

		rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Equal([]string{"unknown-key"}, store.apiKeyCalls)
	})

	t.Run("store api key lookup error returns 401", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{apiKeyErr: errors.New("database unavailable")}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeAPIKey, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
	})
}

func TestAuthenticate_SessionOrAPIKey(t *testing.T) {
	t.Run("valid session cookie authenticates without checking api key", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		sessionUser := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		sid := uuid.New()
		store := &fakeAuthUserStore{
			userBySession: map[uuid.UUID]*models.User{sid: sessionUser},
			userByAPIKey:  map[string]*models.User{"valid-key": apiKeyUser},
		}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sid.String()})
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(sessionUser, next.user)
		is.Equal(1, store.sessionCalls)
		is.Empty(store.apiKeyCalls)
		is.Len(store.refreshCalls, 1)
	})

	t.Run("missing cookie falls back to valid api key", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": apiKeyUser}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(apiKeyUser, next.user)
		is.Zero(store.sessionCalls)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
	})

	t.Run("invalid cookie falls back to valid api key", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": apiKeyUser}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(apiKeyUser, next.user)
		is.Zero(store.sessionCalls)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
	})

	t.Run("unknown session falls back to valid api key", func(t *testing.T) {
		is := assert.New(t)
		must := require.New(t)

		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": apiKeyUser}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: uuid.New().String()})
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(apiKeyUser, next.user)
		is.Equal(1, store.sessionCalls)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
		is.Empty(store.refreshCalls)
	})

	t.Run("invalid cookie and invalid api key return 401", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token unknown-key")

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Zero(store.sessionCalls)
		is.Equal([]string{"unknown-key"}, store.apiKeyCalls)
	})

	t.Run("missing cookie and missing header return 401", func(t *testing.T) {
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		rec, next := serveAuth(store, middleware.AuthModeSessionOrAPIKey, newAuthRequest(http.MethodGet, "/protected"))

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Zero(store.sessionCalls)
		is.Empty(store.apiKeyCalls)
	})
}

func TestAuthenticate_LoginGate(t *testing.T) {
	t.Run("enabled gate rejects unauthenticated request", func(t *testing.T) {
		setLoginGate(t, true)
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		rec, next := serveAuth(store, middleware.AuthModeLoginGate, newAuthRequest(http.MethodGet, "/protected"))

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Zero(store.sessionCalls)
		is.Empty(store.apiKeyCalls)
	})

	t.Run("enabled gate accepts valid session cookie", func(t *testing.T) {
		setLoginGate(t, true)
		is := assert.New(t)
		must := require.New(t)

		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		sid := uuid.New()
		store := &fakeAuthUserStore{userBySession: map[uuid.UUID]*models.User{sid: user}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sid.String()})

		rec, next := serveAuth(store, middleware.AuthModeLoginGate, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(user, next.user)
		is.Equal(1, store.sessionCalls)
		is.Empty(store.apiKeyCalls)
		must.Len(store.refreshCalls, 1)
	})

	t.Run("enabled gate accepts valid api key", func(t *testing.T) {
		setLoginGate(t, true)
		is := assert.New(t)
		must := require.New(t)

		user := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		store := &fakeAuthUserStore{userByAPIKey: map[string]*models.User{"valid-key": user}}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(store, middleware.AuthModeLoginGate, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Same(user, next.user)
		is.Zero(store.sessionCalls)
		is.Equal([]string{"valid-key"}, store.apiKeyCalls)
	})

	t.Run("enabled gate rejects invalid credentials", func(t *testing.T) {
		setLoginGate(t, true)
		is := assert.New(t)
		store := &fakeAuthUserStore{}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token unknown-key")

		rec, next := serveAuth(store, middleware.AuthModeLoginGate, req)

		is.Equal(http.StatusUnauthorized, rec.Code)
		is.False(next.called)
		is.Zero(store.sessionCalls)
		is.Equal([]string{"unknown-key"}, store.apiKeyCalls)
	})

	t.Run("disabled gate allows request without auth or store calls", func(t *testing.T) {
		setLoginGate(t, false)
		is := assert.New(t)
		must := require.New(t)
		store := &fakeAuthUserStore{}

		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Bearer invalid")

		rec, next := serveAuth(store, middleware.AuthModeLoginGate, req)

		is.Equal(http.StatusOK, rec.Code)
		must.True(next.called)
		is.Nil(next.user)
		is.Zero(store.sessionCalls)
		is.Empty(store.apiKeyCalls)
		is.Empty(store.refreshCalls)
	})
}

func TestGetUserFromContext(t *testing.T) {
	user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleAdmin}

	t.Run("empty context returns nil", func(t *testing.T) {
		assert.Nil(t, middleware.GetUserFromContext(context.Background()))
	})

	t.Run("returns stored user", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), middleware.UserContextKey, user)
		assert.Same(t, user, middleware.GetUserFromContext(ctx))
	})

	t.Run("wrong value type returns nil", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), middleware.UserContextKey, "not-a-user")
		assert.Nil(t, middleware.GetUserFromContext(ctx))
	})

	t.Run("different key type returns nil", func(t *testing.T) {
		type otherContextKey string
		ctx := context.WithValue(context.Background(), otherContextKey("user"), user)
		assert.Nil(t, middleware.GetUserFromContext(ctx))
	})
}
