package handlers_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func newHandlerAuthService(repo ports.AuthRepository) *application.AuthService {
	return application.NewAuthService(application.AuthDeps{
		Repository: repo,
		Clock:      ports.SystemClock{},
	})
}

func newAuthTestStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	useTestConfig(t)
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	return store
}

func saveAuthTestUser(t *testing.T, store *sqlite.Sqlite, username, password string) *models.User {
	t.Helper()
	user, err := store.SaveUser(context.Background(), db.SaveUserOpts{
		Username: username,
		Password: password,
	})
	require.NoError(t, err)
	return user
}

func newAuthRequest(method, target, body string, user *models.User) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != nil {
		ctx := context.WithValue(req.Context(), middleware.UserContextKey, user)
		req = req.WithContext(ctx)
	}
	return req
}

func serveAuthRequest(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func findAuthCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func setCookieSecureMode(t *testing.T, mode cfg.CookieSecureSetting) {
	t.Helper()
	prev := cfg.CookieSecureMode()
	cfg.SetCookieSecureMode(mode)
	t.Cleanup(func() { cfg.SetCookieSecureMode(prev) })
}

type authFailingUserStore struct {
	db.UserStore
	getUserErr       error
	saveSessionErr   error
	deleteSessionErr error
	updateUserErr    error
}

func (s authFailingUserStore) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	if s.getUserErr != nil {
		return nil, s.getUserErr
	}
	return s.UserStore.GetUserByUsername(ctx, username)
}

func (s authFailingUserStore) SaveSession(ctx context.Context, userID int32, expiresAt time.Time, persistent bool) (*models.Session, error) {
	if s.saveSessionErr != nil {
		return nil, s.saveSessionErr
	}
	return s.UserStore.SaveSession(ctx, userID, expiresAt, persistent)
}

func (s authFailingUserStore) DeleteSession(ctx context.Context, sessionID uuid.UUID) error {
	if s.deleteSessionErr != nil {
		return s.deleteSessionErr
	}
	return s.UserStore.DeleteSession(ctx, sessionID)
}

func (s authFailingUserStore) UpdateUser(ctx context.Context, opts db.UpdateUserOpts) error {
	if s.updateUserErr != nil {
		return s.updateUserErr
	}
	return s.UserStore.UpdateUser(ctx, opts)
}

func TestLoginHandler(t *testing.T) {
	t.Run("rejects invalid payload", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

		cases := []struct {
			name string
			body string
		}{
			{name: "empty body", body: ""},
			{name: "malformed json", body: `{"username":`},
			{name: "missing username", body: `{"password":"password123"}`},
			{name: "missing password", body: `{"username":"alice"}`},
			{name: "empty username", body: `{"username":"","password":"password123"}`},
			{name: "empty password", body: `{"username":"alice","password":""}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", tc.body, nil))
				require.Equal(t, http.StatusBadRequest, rec.Code)
			})
		}

		count, err := store.Count(`SELECT COUNT(*) FROM sessions`)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("unknown user returns 401", func(t *testing.T) {
		store := newAuthTestStore(t)
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"nobody","password":"password123"}`, nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("wrong password returns 401", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"wrongpassword"}`, nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("successful login sets session cookie and persists session", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"password123"}`, nil))
		require.Equal(t, http.StatusNoContent, rec.Code)

		cookie := findAuthCookie(rec, "koito_session")
		require.NotNil(t, cookie)
		assert.True(t, cookie.HttpOnly)
		assert.Equal(t, "/", cookie.Path)
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		assert.False(t, cookie.Secure)
		assert.WithinDuration(t, time.Now().Add(24*time.Hour), cookie.Expires, time.Minute)

		sessionID, err := uuid.Parse(cookie.Value)
		require.NoError(t, err)
		gotUser, err := store.GetUserBySession(context.Background(), sessionID)
		require.NoError(t, err)
		require.NotNil(t, gotUser)
		assert.Equal(t, user.ID, gotUser.ID)

		var persistent int
		require.NoError(t, store.QueryRow(`SELECT persistent FROM sessions WHERE id = ?`, sessionID.String()).Scan(&persistent))
		assert.Zero(t, persistent)
	})

	t.Run("remember_me sets persistent 30-day session", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"password123","remember_me":true}`, nil))
		require.Equal(t, http.StatusNoContent, rec.Code)

		cookie := findAuthCookie(rec, "koito_session")
		require.NotNil(t, cookie)
		assert.True(t, cookie.HttpOnly)
		assert.Equal(t, "/", cookie.Path)
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		assert.WithinDuration(t, time.Now().Add(30*24*time.Hour), cookie.Expires, time.Minute)

		sessionID, err := uuid.Parse(cookie.Value)
		require.NoError(t, err)
		gotUser, err := store.GetUserBySession(context.Background(), sessionID)
		require.NoError(t, err)
		require.NotNil(t, gotUser)
		assert.Equal(t, user.ID, gotUser.ID)

		var persistent int
		require.NoError(t, store.QueryRow(`SELECT persistent FROM sessions WHERE id = ?`, sessionID.String()).Scan(&persistent))
		assert.Equal(t, 1, persistent)
	})

	t.Run("cookie Secure follows config and request scheme", func(t *testing.T) {
		cases := []struct {
			name       string
			mode       cfg.CookieSecureSetting
			useTLS     bool
			xfp        string
			wantSecure bool
		}{
			{name: "auto plain http", mode: cfg.SecureCookieAuto, wantSecure: false},
			{name: "auto tls", mode: cfg.SecureCookieAuto, useTLS: true, wantSecure: true},
			{name: "auto x-forwarded-proto https", mode: cfg.SecureCookieAuto, xfp: "HTTPS", wantSecure: true},
			{name: "auto first x-forwarded-proto token", mode: cfg.SecureCookieAuto, xfp: "https, http", wantSecure: true},
			{name: "auto http first x-forwarded-proto token", mode: cfg.SecureCookieAuto, xfp: "http, https", wantSecure: false},
			{name: "force true over plain http", mode: cfg.SecureCookieAlways, wantSecure: true},
			{name: "force false over tls and https proxy", mode: cfg.SecureCookieNever, useTLS: true, xfp: "https", wantSecure: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				setCookieSecureMode(t, tc.mode)
				store := newAuthTestStore(t)
				saveAuthTestUser(t, store, "alice", "password123")
				r := chi.NewRouter()
				r.Post("/login", handlers.LoginHandler(newHandlerAuthService(store)))

				req := newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"password123"}`, nil)
				if tc.useTLS {
					req.TLS = &tls.ConnectionState{}
				}
				if tc.xfp != "" {
					req.Header.Set("X-Forwarded-Proto", tc.xfp)
				}
				rec := serveAuthRequest(r, req)
				require.Equal(t, http.StatusNoContent, rec.Code)

				cookie := findAuthCookie(rec, "koito_session")
				require.NotNil(t, cookie)
				assert.Equal(t, tc.wantSecure, cookie.Secure)
				assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
				assert.True(t, cookie.HttpOnly)
			})
		}
	})

	t.Run("user lookup store error returns 500", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "password123")
		failing := authFailingUserStore{UserStore: store, getUserErr: errors.New("store failure")}
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(failing)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"password123"}`, nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("save session store error returns 500", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "password123")
		failing := authFailingUserStore{UserStore: store, saveSessionErr: errors.New("store failure")}
		r := chi.NewRouter()
		r.Post("/login", handlers.LoginHandler(newHandlerAuthService(failing)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPost, "/login", `{"username":"alice","password":"password123"}`, nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)

		count, err := store.Count(`SELECT COUNT(*) FROM sessions`)
		require.NoError(t, err)
		assert.Zero(t, count)
	})
}

func TestLogoutHandler(t *testing.T) {
	t.Run("valid cookie deletes session and clears cookie", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		session, err := store.SaveSession(context.Background(), user.ID, time.Now().Add(time.Hour), false)
		require.NoError(t, err)
		r := chi.NewRouter()
		r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(store)))

		req := newAuthRequest(http.MethodPost, "/logout", "", nil)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})
		rec := serveAuthRequest(r, req)
		require.Equal(t, http.StatusNoContent, rec.Code)

		count, err := store.Count(`SELECT COUNT(*) FROM sessions`)
		require.NoError(t, err)
		assert.Zero(t, count)

		cookie := findAuthCookie(rec, "koito_session")
		require.NotNil(t, cookie)
		assert.Empty(t, cookie.Value)
		assert.Equal(t, -1, cookie.MaxAge)
		assert.True(t, cookie.HttpOnly)
		assert.Equal(t, "/", cookie.Path)
		assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		assert.False(t, cookie.Secure)
	})

	t.Run("missing or malformed cookie still clears cookie", func(t *testing.T) {
		cases := []struct {
			name      string
			cookieVal string
			hasCookie bool
		}{
			{name: "no cookie"},
			{name: "malformed uuid", cookieVal: "not-a-uuid", hasCookie: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAuthTestStore(t)
				r := chi.NewRouter()
				r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(store)))

				req := newAuthRequest(http.MethodPost, "/logout", "", nil)
				if tc.hasCookie {
					req.AddCookie(&http.Cookie{Name: "koito_session", Value: tc.cookieVal})
				}
				rec := serveAuthRequest(r, req)
				require.Equal(t, http.StatusNoContent, rec.Code)

				cookie := findAuthCookie(rec, "koito_session")
				require.NotNil(t, cookie)
				assert.Empty(t, cookie.Value)
				assert.Equal(t, -1, cookie.MaxAge)
			})
		}
	})

	t.Run("delete session store error still returns 204", func(t *testing.T) {
		store := newAuthTestStore(t)
		failing := authFailingUserStore{UserStore: store, deleteSessionErr: errors.New("store failure")}
		r := chi.NewRouter()
		r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(failing)))

		req := newAuthRequest(http.MethodPost, "/logout", "", nil)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: uuid.New().String()})
		rec := serveAuthRequest(r, req)
		require.Equal(t, http.StatusNoContent, rec.Code)

		cookie := findAuthCookie(rec, "koito_session")
		require.NotNil(t, cookie)
		assert.Empty(t, cookie.Value)
		assert.Equal(t, -1, cookie.MaxAge)
	})

	t.Run("clearing cookie Secure follows config and request scheme", func(t *testing.T) {
		cases := []struct {
			name       string
			mode       cfg.CookieSecureSetting
			useTLS     bool
			xfp        string
			wantSecure bool
		}{
			{name: "auto plain http", mode: cfg.SecureCookieAuto, wantSecure: false},
			{name: "auto tls", mode: cfg.SecureCookieAuto, useTLS: true, wantSecure: true},
			{name: "auto x-forwarded-proto https", mode: cfg.SecureCookieAuto, xfp: "https", wantSecure: true},
			{name: "force true over plain http", mode: cfg.SecureCookieAlways, wantSecure: true},
			{name: "force false over tls", mode: cfg.SecureCookieNever, useTLS: true, xfp: "https", wantSecure: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				setCookieSecureMode(t, tc.mode)
				store := newAuthTestStore(t)
				r := chi.NewRouter()
				r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(store)))

				req := newAuthRequest(http.MethodPost, "/logout", "", nil)
				if tc.useTLS {
					req.TLS = &tls.ConnectionState{}
				}
				if tc.xfp != "" {
					req.Header.Set("X-Forwarded-Proto", tc.xfp)
				}
				rec := serveAuthRequest(r, req)
				require.Equal(t, http.StatusNoContent, rec.Code)

				cookie := findAuthCookie(rec, "koito_session")
				require.NotNil(t, cookie)
				assert.Equal(t, tc.wantSecure, cookie.Secure)
				assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
				assert.Equal(t, -1, cookie.MaxAge)
			})
		}
	})

	t.Run("cross-origin requests are rejected without deleting session or cookie", func(t *testing.T) {
		cases := []struct {
			name   string
			host   string
			origin string
			refer  string
		}{
			{name: "foreign Origin", origin: "https://evil.example"},
			{name: "foreign Origin with different port", origin: "https://example.com:8443"},
			{name: "foreign Referer", refer: "https://evil.example/logout"},
			{name: "malformed Origin", origin: "http://[::1"},
			{name: "null Origin", origin: "null"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAuthTestStore(t)
				user := saveAuthTestUser(t, store, "alice", "password123")
				session, err := store.SaveSession(context.Background(), user.ID, time.Now().Add(time.Hour), false)
				require.NoError(t, err)
				r := chi.NewRouter()
				r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(store)))

				req := newAuthRequest(http.MethodPost, "/logout", "", nil)
				if tc.host != "" {
					req.Host = tc.host
				}
				if tc.origin != "" {
					req.Header.Set("Origin", tc.origin)
				}
				if tc.refer != "" {
					req.Header.Set("Referer", tc.refer)
				}
				req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})

				rec := serveAuthRequest(r, req)
				require.Equal(t, http.StatusForbidden, rec.Code)
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				assert.JSONEq(t, `{"error":"cross-origin request forbidden"}`, rec.Body.String())
				assert.Nil(t, findAuthCookie(rec, "koito_session"))

				count, err := store.Count(`SELECT COUNT(*) FROM sessions WHERE id = ?`, session.ID.String())
				require.NoError(t, err)
				assert.Equal(t, 1, count)

				got, err := store.GetUserBySession(context.Background(), session.ID)
				require.NoError(t, err)
				assert.NotNil(t, got)
			})
		}
	})

	t.Run("same-origin Origin deletes session and clears cookie", func(t *testing.T) {
		cases := []struct {
			name   string
			host   string
			origin string
		}{
			{name: "case insensitive host", host: "example.com", origin: "https://EXAMPLE.com"},
			{name: "http scheme ignored", host: "example.com", origin: "http://example.com"},
			{name: "matching port with case insensitive host", host: "Example.com:4110", origin: "https://example.com:4110"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAuthTestStore(t)
				user := saveAuthTestUser(t, store, "alice", "password123")
				session, err := store.SaveSession(context.Background(), user.ID, time.Now().Add(time.Hour), false)
				require.NoError(t, err)
				r := chi.NewRouter()
				r.Post("/logout", handlers.LogoutHandler(newHandlerAuthService(store)))

				req := newAuthRequest(http.MethodPost, "/logout", "", nil)
				req.Host = tc.host
				req.Header.Set("Origin", tc.origin)
				req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})

				rec := serveAuthRequest(r, req)
				require.Equal(t, http.StatusNoContent, rec.Code)
				assert.NotNil(t, findAuthCookie(rec, "koito_session"))

				count, err := store.Count(`SELECT COUNT(*) FROM sessions WHERE id = ?`, session.ID.String())
				require.NoError(t, err)
				assert.Zero(t, count)
			})
		}
	})
}

func TestMeHandler(t *testing.T) {
	t.Run("returns current user without password", func(t *testing.T) {
		_ = newAuthTestStore(t)
		user := &models.User{
			ID:       7,
			Username: "alice",
			Role:     models.UserRoleAdmin,
			Password: []byte("$2a$fake-hash"),
		}
		r := chi.NewRouter()
		r.Get("/user", handlers.MeHandler())

		rec := serveAuthRequest(r, newAuthRequest(http.MethodGet, "/user", "", user))
		require.Equal(t, http.StatusOK, rec.Code)

		raw := rec.Body.Bytes()
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		assert.Equal(t, float64(7), body["id"])
		assert.Equal(t, "alice", body["username"])
		assert.Equal(t, "admin", body["role"])
		_, hasPassword := body["password"]
		assert.False(t, hasPassword)
		assert.NotContains(t, string(raw), "$2a$")
	})

	t.Run("unauthorized without user", func(t *testing.T) {
		_ = newAuthTestStore(t)
		r := chi.NewRouter()
		r.Get("/user", handlers.MeHandler())

		rec := serveAuthRequest(r, newAuthRequest(http.MethodGet, "/user", "", nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestUpdateUserHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := newAuthTestStore(t)
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"newalice"}`, nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("rejects invalid payload", func(t *testing.T) {
		cases := []struct {
			name string
			body string
		}{
			{name: "empty body", body: ""},
			{name: "malformed json", body: `{"username":`},
			{name: "no changes", body: `{}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newAuthTestStore(t)
				user := saveAuthTestUser(t, store, "alice", "password123")
				r := chi.NewRouter()
				r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

				rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", tc.body, user))
				require.Equal(t, http.StatusBadRequest, rec.Code)

				existing, err := store.GetUserByUsername(context.Background(), "alice")
				require.NoError(t, err)
				require.NotNil(t, existing)
				assert.Equal(t, user.ID, existing.ID)
			})
		}
	})

	t.Run("updates username and password", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "oldpassword123")
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"newalice","password":"newpassword123"}`, user))
		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())

		ctx := context.Background()
		updated, err := store.GetUserByUsername(ctx, "newalice")
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, user.ID, updated.ID)
		assert.Equal(t, "newalice", updated.Username)
		require.NoError(t, bcrypt.CompareHashAndPassword(updated.Password, []byte("newpassword123")))
		require.Error(t, bcrypt.CompareHashAndPassword(updated.Password, []byte("oldpassword123")))

		old, err := store.GetUserByUsername(ctx, "alice")
		require.NoError(t, err)
		assert.Nil(t, old)
	})

	t.Run("invalid username returns 400 without changing user", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"bad name"}`, user))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		existing, err := store.GetUserByUsername(context.Background(), "alice")
		require.NoError(t, err)
		require.NotNil(t, existing)
		assert.Equal(t, user.ID, existing.ID)
		assert.NoError(t, bcrypt.CompareHashAndPassword(existing.Password, []byte("password123")))
	})

	t.Run("short password returns 400 without changing user", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"password":"short"}`, user))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		existing, err := store.GetUserByUsername(context.Background(), "alice")
		require.NoError(t, err)
		require.NotNil(t, existing)
		assert.Equal(t, user.ID, existing.ID)
		assert.NoError(t, bcrypt.CompareHashAndPassword(existing.Password, []byte("password123")))
	})

	t.Run("duplicate username returns 409 without changing users", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "alicepass123")
		bob := saveAuthTestUser(t, store, "bob", "bobpass123")
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"alice"}`, bob))
		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		alice, err := store.GetUserByUsername(context.Background(), "alice")
		require.NoError(t, err)
		require.NotNil(t, alice)
		assert.NoError(t, bcrypt.CompareHashAndPassword(alice.Password, []byte("alicepass123")))

		storedBob, err := store.GetUserByUsername(context.Background(), "bob")
		require.NoError(t, err)
		require.NotNil(t, storedBob)
		assert.Equal(t, bob.ID, storedBob.ID)
		assert.NoError(t, bcrypt.CompareHashAndPassword(storedBob.Password, []byte("bobpass123")))
	})

	t.Run("store error returns 500", func(t *testing.T) {
		store := newAuthTestStore(t)
		user := saveAuthTestUser(t, store, "alice", "password123")
		failing := authFailingUserStore{UserStore: store, updateUserErr: errors.New("store failure")}
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(failing)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"newalice"}`, user))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotContains(t, rec.Body.String(), "store failure")

		existing, err := store.GetUserByUsername(context.Background(), "alice")
		require.NoError(t, err)
		require.NotNil(t, existing)
		assert.Equal(t, user.ID, existing.ID)
	})
}
