package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

func newRouteAuthTest(t *testing.T) (*chi.Mux, *atomic.Bool, *sqlite.Sqlite) {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	cache := memkv.NewStore(10 * time.Minute)
	t.Cleanup(cache.Close)
	imageCache := imagecache.New(t.TempDir())
	imageProvider := &images.MockFinder{}
	mbzc := &mbz.MbzErrorCaller{}
	app := buildApplication(applicationOptions{
		store:         store,
		mbzc:          mbzc,
		imageProvider: imageProvider,
		imageCache:    imageCache,
		cache:         cache,
	})
	ready := &atomic.Bool{}
	r := chi.NewRouter()
	bindRoutes(r, ready, app)
	return r, ready, store
}

func useRouteLoginGate(t *testing.T, enabled bool) {
	t.Helper()
	cfg.SetLoginGate(enabled)
	t.Cleanup(func() { cfg.SetLoginGate(false) })
}

func doRouteRequest(r http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRouteAuth_ProtectedRoutesRequireAuth(t *testing.T) {
	useRouteLoginGate(t, true)
	r, _, _ := newRouteAuthTest(t)

	cases := []struct {
		name   string
		method string
		target string
	}{
		{name: "login gate read", method: http.MethodGet, target: "/apis/web/v1/artist/1"},
		{name: "login gate unresolved read", method: http.MethodGet, target: "/apis/web/v1/artists/unresolved"},
		{name: "login gate resolution candidates read", method: http.MethodGet, target: "/apis/web/v1/artist/1/resolution-candidates"},
		{name: "export", method: http.MethodGet, target: "/apis/web/v1/export"},
		{name: "purge data", method: http.MethodDelete, target: "/apis/web/v1/data"},
		{name: "api keys", method: http.MethodGet, target: "/apis/web/v1/user/apikeys"},
		{name: "submit listen", method: http.MethodPost, target: "/apis/web/v1/listens"},
		{name: "lbz submit-listens", method: http.MethodPost, target: "/apis/listenbrainz/1/submit-listens"},
		{name: "lbz validate-token", method: http.MethodGet, target: "/apis/listenbrainz/1/validate-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRouteRequest(r, tc.method, tc.target, "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		})
	}
}

func TestRouteAuth_LoginRateLimit(t *testing.T) {
	r, _, _ := newRouteAuthTest(t)

	for i := 1; i <= 10; i++ {
		rec := doRouteRequest(r, http.MethodPost, "/apis/web/v1/login", `{"username":""}`)
		require.NotEqual(t, http.StatusTooManyRequests, rec.Code, "request %d should not be rate limited", i)
		require.Equal(t, http.StatusBadRequest, rec.Code, "request %d should reject invalid payload", i)
	}

	rec := doRouteRequest(r, http.MethodPost, "/apis/web/v1/login", `{"username":""}`)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "{\"error\":\"too many requests\"}\n", rec.Body.String())
}

func TestRouteAuth_HealthReadiness(t *testing.T) {
	r, ready, _ := newRouteAuthTest(t)

	rec := doRouteRequest(r, http.MethodGet, "/apis/web/v1/health", "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	ready.Store(true)
	rec = doRouteRequest(r, http.MethodGet, "/apis/web/v1/health", "")
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteAuth_LoginGate(t *testing.T) {
	t.Run("off allows unauthenticated read", func(t *testing.T) {
		useRouteLoginGate(t, false)
		r, _, _ := newRouteAuthTest(t)

		rec := doRouteRequest(r, http.MethodGet, "/apis/web/v1/artist/1", "")
		require.NotEqual(t, http.StatusUnauthorized, rec.Code)
		require.Equal(t, http.StatusNotFound, rec.Code)

		rec = doRouteRequest(r, http.MethodGet, "/apis/web/v1/artist/1/resolution-candidates", "")
		require.NotEqual(t, http.StatusUnauthorized, rec.Code)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("on rejects unauthenticated read", func(t *testing.T) {
		useRouteLoginGate(t, true)
		r, _, _ := newRouteAuthTest(t)

		rec := doRouteRequest(r, http.MethodGet, "/apis/web/v1/artist/1", "")
		require.Equal(t, http.StatusUnauthorized, rec.Code)

		rec = doRouteRequest(r, http.MethodGet, "/apis/web/v1/artist/1/resolution-candidates", "")
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("on accepts valid api key", func(t *testing.T) {
		useRouteLoginGate(t, true)
		r, _, store := newRouteAuthTest(t)
		ctx := context.Background()

		user, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "password123"})
		require.NoError(t, err)
		_, err = store.SaveApiKey(ctx, db.SaveApiKeyOpts{UserID: user.ID, Key: application.HashAPIKey("route-test-key"), Label: "test"})
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/apis/web/v1/artist/1", nil)
		req.Header.Set("Authorization", "Token route-test-key")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("on accepts valid session cookie", func(t *testing.T) {
		useRouteLoginGate(t, true)
		r, _, store := newRouteAuthTest(t)
		ctx := context.Background()

		user, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "password123"})
		require.NoError(t, err)
		session, err := store.SaveSession(ctx, user.ID, time.Now().Add(time.Hour), false)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/apis/web/v1/artist/1", nil)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: session.ID.String()})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})
}
