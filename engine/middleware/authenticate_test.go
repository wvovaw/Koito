package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
)

type fakeAuthenticator struct {
	sessionFn func(ctx context.Context, cookieValue string) (*models.User, error)
	apiKeyFn  func(ctx context.Context, authorizationHeader string) (*models.User, error)

	sessionCalls []string
	apiKeyCalls  []string
}

func (f *fakeAuthenticator) AuthenticateSession(ctx context.Context, cookieValue string) (*models.User, error) {
	f.sessionCalls = append(f.sessionCalls, cookieValue)
	if f.sessionFn == nil {
		return nil, errors.New("unexpected session call")
	}
	return f.sessionFn(ctx, cookieValue)
}

func (f *fakeAuthenticator) AuthenticateAPIKey(ctx context.Context, authorizationHeader string) (*models.User, error) {
	f.apiKeyCalls = append(f.apiKeyCalls, authorizationHeader)
	if f.apiKeyFn == nil {
		return nil, errors.New("unexpected api key call")
	}
	return f.apiKeyFn(ctx, authorizationHeader)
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

func serveAuth(auth middleware.Authenticator, mode middleware.AuthMode, loginGate func() bool, req *http.Request) (*httptest.ResponseRecorder, *nextRecorder) {
	rec := httptest.NewRecorder()
	next := &nextRecorder{}
	middleware.Authenticate(auth, mode, loginGate)(next).ServeHTTP(rec, req)
	return rec, next
}

func gateFunc(enabled bool) func() bool {
	return func() bool { return enabled }
}

func TestAuthenticate_SessionCookie(t *testing.T) {
	t.Run("valid session cookie authenticates and injects user", func(t *testing.T) {
		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return user, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "session-value"})

		rec, next := serveAuth(auth, middleware.AuthModeSessionCookie, nil, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, user, next.user)
		assert.Equal(t, []string{"session-value"}, auth.sessionCalls)
	})

	t.Run("missing cookie returns 401 without calling service", func(t *testing.T) {
		auth := &fakeAuthenticator{}

		rec, next := serveAuth(auth, middleware.AuthModeSessionCookie, nil, newAuthRequest(http.MethodGet, "/protected"))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Empty(t, auth.sessionCalls)
	})

	t.Run("invalid or unknown cookie returns 401", func(t *testing.T) {
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return nil, errors.New("unauthorized") },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})

		rec, next := serveAuth(auth, middleware.AuthModeSessionCookie, nil, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Equal(t, []string{"not-a-uuid"}, auth.sessionCalls)
	})

	t.Run("nil user without error returns 401", func(t *testing.T) {
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return nil, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "session-value"})

		rec, next := serveAuth(auth, middleware.AuthModeSessionCookie, nil, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
	})
}

func TestAuthenticate_APIKey(t *testing.T) {
	t.Run("missing authorization header returns 401 without calling service", func(t *testing.T) {
		auth := &fakeAuthenticator{}

		rec, next := serveAuth(auth, middleware.AuthModeAPIKey, nil, newAuthRequest(http.MethodGet, "/protected"))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Empty(t, auth.apiKeyCalls)
	})

	t.Run("authorization header is forwarded to the service", func(t *testing.T) {
		user := &models.User{ID: 2, Username: "bob", Role: models.UserRoleAdmin}
		auth := &fakeAuthenticator{
			apiKeyFn: func(context.Context, string) (*models.User, error) { return user, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeAPIKey, nil, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, user, next.user)
		assert.Equal(t, []string{"Token valid-key"}, auth.apiKeyCalls)
	})

	t.Run("invalid header or unknown key returns 401", func(t *testing.T) {
		auth := &fakeAuthenticator{
			apiKeyFn: func(context.Context, string) (*models.User, error) { return nil, errors.New("unauthorized") },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Bearer valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeAPIKey, nil, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Equal(t, []string{"Bearer valid-key"}, auth.apiKeyCalls)
	})
}

func TestAuthenticate_SessionOrAPIKey(t *testing.T) {
	t.Run("valid session cookie authenticates without checking api key", func(t *testing.T) {
		sessionUser := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return sessionUser, nil },
			apiKeyFn:  func(context.Context, string) (*models.User, error) { return apiKeyUser, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "sid"})
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeSessionOrAPIKey, nil, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, sessionUser, next.user)
		assert.Equal(t, []string{"sid"}, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
	})

	t.Run("missing cookie falls back to valid api key", func(t *testing.T) {
		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			apiKeyFn: func(context.Context, string) (*models.User, error) { return apiKeyUser, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeSessionOrAPIKey, nil, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, apiKeyUser, next.user)
		assert.Empty(t, auth.sessionCalls)
		assert.Equal(t, []string{"Token valid-key"}, auth.apiKeyCalls)
	})

	t.Run("invalid cookie falls back to valid api key", func(t *testing.T) {
		apiKeyUser := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return nil, errors.New("invalid") },
			apiKeyFn:  func(context.Context, string) (*models.User, error) { return apiKeyUser, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeSessionOrAPIKey, nil, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, apiKeyUser, next.user)
		assert.Equal(t, []string{"not-a-uuid"}, auth.sessionCalls)
		assert.Equal(t, []string{"Token valid-key"}, auth.apiKeyCalls)
	})

	t.Run("invalid cookie and invalid api key return 401", func(t *testing.T) {
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return nil, errors.New("invalid") },
			apiKeyFn:  func(context.Context, string) (*models.User, error) { return nil, errors.New("invalid") },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token unknown-key")

		rec, next := serveAuth(auth, middleware.AuthModeSessionOrAPIKey, nil, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Equal(t, []string{"not-a-uuid"}, auth.sessionCalls)
		assert.Equal(t, []string{"Token unknown-key"}, auth.apiKeyCalls)
	})

	t.Run("missing cookie and missing header return 401", func(t *testing.T) {
		auth := &fakeAuthenticator{}

		rec, next := serveAuth(auth, middleware.AuthModeSessionOrAPIKey, nil, newAuthRequest(http.MethodGet, "/protected"))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Empty(t, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
	})
}

func TestAuthenticate_LoginGate(t *testing.T) {
	t.Run("enabled gate rejects unauthenticated request", func(t *testing.T) {
		auth := &fakeAuthenticator{}

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, gateFunc(true), newAuthRequest(http.MethodGet, "/protected"))

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Empty(t, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
	})

	t.Run("enabled gate accepts valid session cookie", func(t *testing.T) {
		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return user, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "sid"})

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, gateFunc(true), req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, user, next.user)
		assert.Equal(t, []string{"sid"}, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
	})

	t.Run("enabled gate accepts valid api key", func(t *testing.T) {
		user := &models.User{ID: 2, Username: "bob", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			apiKeyFn: func(context.Context, string) (*models.User, error) { return user, nil },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.Header.Set("Authorization", "Token valid-key")

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, gateFunc(true), req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Same(t, user, next.user)
		assert.Empty(t, auth.sessionCalls)
		assert.Equal(t, []string{"Token valid-key"}, auth.apiKeyCalls)
	})

	t.Run("enabled gate rejects invalid credentials", func(t *testing.T) {
		auth := &fakeAuthenticator{
			sessionFn: func(context.Context, string) (*models.User, error) { return nil, errors.New("invalid") },
			apiKeyFn:  func(context.Context, string) (*models.User, error) { return nil, errors.New("invalid") },
		}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Token unknown-key")

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, gateFunc(true), req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.False(t, next.called)
		assert.Equal(t, []string{"not-a-uuid"}, auth.sessionCalls)
		assert.Equal(t, []string{"Token unknown-key"}, auth.apiKeyCalls)
	})

	t.Run("disabled gate allows request without auth or service calls", func(t *testing.T) {
		auth := &fakeAuthenticator{}
		req := newAuthRequest(http.MethodGet, "/protected")
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: "not-a-uuid"})
		req.Header.Set("Authorization", "Bearer invalid")

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, gateFunc(false), req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.True(t, next.called)
		assert.Nil(t, next.user)
		assert.Empty(t, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
	})

	t.Run("gate is evaluated per request", func(t *testing.T) {
		enabled := false
		user := &models.User{ID: 1, Username: "alice", Role: models.UserRoleUser}
		auth := &fakeAuthenticator{
			apiKeyFn: func(context.Context, string) (*models.User, error) { return user, nil },
		}
		handler := middleware.Authenticate(auth, middleware.AuthModeLoginGate, func() bool { return enabled })(&nextRecorder{})

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Token valid-key")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, auth.apiKeyCalls)

		enabled = true
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []string{"Token valid-key"}, auth.apiKeyCalls)
	})

	t.Run("nil gate behaves as disabled", func(t *testing.T) {
		auth := &fakeAuthenticator{}

		rec, next := serveAuth(auth, middleware.AuthModeLoginGate, nil, newAuthRequest(http.MethodGet, "/protected"))

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, next.called)
		assert.Nil(t, next.user)
		assert.Empty(t, auth.sessionCalls)
		assert.Empty(t, auth.apiKeyCalls)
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
