package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
)

func useRouteAllowedOrigins(t *testing.T, origins []string) {
	t.Helper()
	prev := append([]string(nil), cfg.AllowedOrigins()...)
	cfg.SetAllowedOrigins(origins)
	t.Cleanup(func() { cfg.SetAllowedOrigins(prev) })
}

func doRouteCORSRequest(r http.Handler, method, target, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func doRoutePreflight(r http.Handler, target, origin, requestMethod, requestHeaders string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodOptions, target, nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", requestMethod)
	if requestHeaders != "" {
		req.Header.Set("Access-Control-Request-Headers", requestHeaders)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func assertNoCORSHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Methods"))
	assert.Empty(t, rec.Header().Get("Access-Control-Allow-Headers"))
	assert.Empty(t, rec.Header().Get("Access-Control-Expose-Headers"))
}

func TestRouteCORS_WebPreflight(t *testing.T) {
	useRouteAllowedOrigins(t, []string{"https://app.example"})
	r, _, _ := newRouteAuthTest(t)

	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"} {
		t.Run(method, func(t *testing.T) {
			rec := doRoutePreflight(r, "/apis/web/v1/artist/1", "https://app.example", method, "Authorization, Content-Type, Accept")
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "https://app.example", rec.Header().Get("Access-Control-Allow-Origin"))
			assert.Equal(t, method, rec.Header().Get("Access-Control-Allow-Methods"))
			allowHeaders := rec.Header().Get("Access-Control-Allow-Headers")
			assert.Contains(t, allowHeaders, "Authorization")
			assert.Contains(t, allowHeaders, "Content-Type")
			assert.Contains(t, allowHeaders, "Accept")
			assert.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
			assert.Contains(t, rec.Header().Get("Vary"), "Origin")
		})
	}
}

func TestRouteCORS_WebPreflightRejectsDisallowed(t *testing.T) {
	useRouteAllowedOrigins(t, []string{"https://app.example"})
	r, _, _ := newRouteAuthTest(t)

	cases := []struct {
		name           string
		origin         string
		requestMethod  string
		requestHeaders string
	}{
		{name: "origin", origin: "https://evil.example", requestMethod: "PATCH", requestHeaders: "Authorization"},
		{name: "method", origin: "https://app.example", requestMethod: "TRACE", requestHeaders: "Authorization"},
		{name: "header", origin: "https://app.example", requestMethod: "GET", requestHeaders: "X-Custom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRoutePreflight(r, "/apis/web/v1/artist/1", tc.origin, tc.requestMethod, tc.requestHeaders)
			require.Equal(t, http.StatusOK, rec.Code)
			assertNoCORSHeaders(t, rec)
		})
	}
}

func TestRouteCORS_WebActualRequest(t *testing.T) {
	useRouteAllowedOrigins(t, []string{"https://app.example"})
	r, _, _ := newRouteAuthTest(t)

	t.Run("allowed origin", func(t *testing.T) {
		rec := doRouteCORSRequest(r, http.MethodGet, "/apis/web/v1/config", "https://app.example")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "https://app.example", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
		exposed := rec.Header().Get("Access-Control-Expose-Headers")
		assert.Contains(t, exposed, "Content-Disposition")
		assert.Contains(t, exposed, "X-Request-Id")
	})

	t.Run("disallowed origin", func(t *testing.T) {
		rec := doRouteCORSRequest(r, http.MethodGet, "/apis/web/v1/config", "https://evil.example")
		require.Equal(t, http.StatusOK, rec.Code)
		assertNoCORSHeaders(t, rec)
	})
}

func TestRouteCORS_WebWildcard(t *testing.T) {
	useRouteAllowedOrigins(t, []string{"*"})
	r, _, _ := newRouteAuthTest(t)

	preflight := doRoutePreflight(r, "/apis/web/v1/artist/1", "https://client.example", "POST", "Authorization, Content-Type")
	require.Equal(t, http.StatusOK, preflight.Code)
	assert.Equal(t, "*", preflight.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "POST", preflight.Header().Get("Access-Control-Allow-Methods"))
	allowHeaders := preflight.Header().Get("Access-Control-Allow-Headers")
	assert.Contains(t, allowHeaders, "Authorization")
	assert.Contains(t, allowHeaders, "Content-Type")
	assert.Empty(t, preflight.Header().Get("Access-Control-Allow-Credentials"))

	actual := doRouteCORSRequest(r, http.MethodGet, "/apis/web/v1/config", "https://client.example")
	require.Equal(t, http.StatusOK, actual.Code)
	assert.Equal(t, "*", actual.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, actual.Header().Get("Access-Control-Allow-Credentials"))
}

func TestRouteCORS_WebDisabledWhenOriginsEmpty(t *testing.T) {
	cases := []struct {
		name    string
		origins []string
	}{
		{name: "nil", origins: nil},
		{name: "empty", origins: []string{}},
		{name: "blank env", origins: []string{""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useRouteAllowedOrigins(t, tc.origins)
			r, _, _ := newRouteAuthTest(t)

			actual := doRouteCORSRequest(r, http.MethodGet, "/apis/web/v1/config", "https://app.example")
			require.Equal(t, http.StatusOK, actual.Code)
			assertNoCORSHeaders(t, actual)

			preflight := doRoutePreflight(r, "/apis/web/v1/artist/1", "https://app.example", "PATCH", "Authorization")
			assertNoCORSHeaders(t, preflight)
		})
	}
}

func TestRouteCORS_ListenBrainz(t *testing.T) {
	cases := []struct {
		name       string
		webOrigins []string
	}{
		{name: "web cors disabled", webOrigins: []string{""}},
		{name: "web cors allows another origin", webOrigins: []string{"https://app.example"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			useRouteAllowedOrigins(t, tc.webOrigins)
			r, _, store := newRouteAuthTest(t)

			preflight := doRoutePreflight(r, "/apis/listenbrainz/1/submit-listens", "https://lbz-client.example", "POST", "Authorization, Content-Type")
			require.Equal(t, http.StatusOK, preflight.Code)
			assert.Equal(t, "*", preflight.Header().Get("Access-Control-Allow-Origin"))
			assert.Equal(t, "POST", preflight.Header().Get("Access-Control-Allow-Methods"))
			allowHeaders := preflight.Header().Get("Access-Control-Allow-Headers")
			assert.Contains(t, allowHeaders, "Authorization")
			assert.Contains(t, allowHeaders, "Content-Type")

			ctx := context.Background()
			user, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "lbz", Password: "password123"})
			require.NoError(t, err)
			_, err = store.SaveApiKey(ctx, db.SaveApiKeyOpts{UserID: user.ID, Key: application.HashAPIKey("lbz-cors-key"), Label: "cors"})
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodGet, "/apis/listenbrainz/1/validate-token", nil)
			req.Header.Set("Origin", "https://lbz-client.example")
			req.Header.Set("Authorization", "Token lbz-cors-key")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		})
	}
}
