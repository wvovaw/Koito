package engine

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	staticSecret = "SECRET-OUTSIDE-ROOT"
	staticIndex  = "<html><body>index-from-temp-workdir</body></html>"
)

type staticFixture struct {
	workDir   string
	buildDir  string
	publicDir string
	jsBody    []byte
	jsGzBody  []byte
}

func newStaticFixture(t *testing.T) *staticFixture {
	t.Helper()
	workDir := t.TempDir()
	f := &staticFixture{
		workDir:   workDir,
		buildDir:  filepath.Join(workDir, "apps", "web", "build", "client"),
		publicDir: filepath.Join(workDir, "apps", "web", "public"),
		jsBody:    []byte(`console.log("app");`),
	}

	f.jsGzBody = gzipBytes(t, f.jsBody)
	writeFile := func(name string, data []byte) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
		require.NoError(t, os.WriteFile(name, data, 0o644))
	}

	writeFile(filepath.Join(f.buildDir, "index.html"), []byte(staticIndex))
	writeFile(filepath.Join(f.buildDir, "assets", "app.abc123.js"), f.jsBody)
	writeFile(filepath.Join(f.buildDir, "assets", "app.abc123.js.gz"), f.jsGzBody)
	writeFile(filepath.Join(f.buildDir, "assets", "no-gzip.js"), []byte(`console.log("plain");`))
	writeFile(filepath.Join(f.buildDir, "assets", "style.css"), []byte(`body { color: red; }`))
	writeFile(filepath.Join(f.buildDir, "assets", "logo.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	writeFile(filepath.Join(f.buildDir, "assets", "photo.jpg"), []byte("fake-jpg"))
	writeFile(filepath.Join(f.buildDir, "assets", "data.json"), []byte(`{"ok":true}`))
	writeFile(filepath.Join(f.buildDir, "assets", "my file ü.js"), []byte("unicode"))
	writeFile(filepath.Join(f.buildDir, "robots.txt"), []byte("User-agent: *"))

	writeFile(filepath.Join(f.publicDir, "file.png"), []byte("fake-png"))
	writeFile(filepath.Join(f.publicDir, "favicon.ico"), []byte("fake-ico"))
	writeFile(filepath.Join(f.publicDir, "site.webmanifest"), []byte(`{"name":"koito"}`))

	// Secrets outside both static roots.
	writeFile(filepath.Join(workDir, "apps", "web", "secret.txt"), []byte(staticSecret))
	writeFile(filepath.Join(workDir, "secret.txt"), []byte(staticSecret))

	return f
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(data)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func newStaticRouter(t *testing.T, workDir string) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	r.Use(chimiddleware.GetHead)
	registerStaticRoutes(r, workDir)
	return r
}

func doStaticRequest(r http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestStaticServer_UsesWorkDirAndSPAFallback(t *testing.T) {
	f := newStaticFixture(t)
	r := newStaticRouter(t, f.workDir)

	cases := []struct {
		name          string
		target        string
		wantCache     string
		wantBody      string
		wantContentTy string
	}{
		{
			name:          "root serves index",
			target:        "/",
			wantCache:     "no-cache, no-store, must-revalidate",
			wantBody:      staticIndex,
			wantContentTy: "text/html",
		},
		{
			name:          "unknown route falls back to index",
			target:        "/artist/123",
			wantCache:     "no-cache, no-store, must-revalidate",
			wantBody:      staticIndex,
			wantContentTy: "text/html",
		},
		{
			name:          "index html is not immutable",
			target:        "/index.html",
			wantCache:     "no-cache",
			wantBody:      staticIndex,
			wantContentTy: "text/html",
		},
		{
			name:          "known non-asset file is no-cache",
			target:        "/robots.txt",
			wantCache:     "no-cache",
			wantBody:      "User-agent: *",
			wantContentTy: "text/plain",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doStaticRequest(r, http.MethodGet, tc.target, nil)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tc.wantBody, rec.Body.String())
			assert.Equal(t, tc.wantCache, rec.Header().Get("Cache-Control"))
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.wantContentTy)
			assert.NotContains(t, rec.Header().Get("Cache-Control"), "immutable")
		})
	}
}

func TestStaticServer_CacheAndGzip(t *testing.T) {
	f := newStaticFixture(t)
	r := newStaticRouter(t, f.workDir)

	cases := []struct {
		name            string
		method          string
		target          string
		headers         map[string]string
		wantStatus      int
		wantCache       string
		wantBody        string
		wantContentType string
		wantEncoding    string
		wantVary        bool
	}{
		{
			name:            "hashed js is immutable",
			method:          http.MethodGet,
			target:          "/assets/app.abc123.js",
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        string(f.jsBody),
			wantContentType: "javascript",
		},
		{
			name:            "hashed js serves precompressed gzip",
			method:          http.MethodGet,
			target:          "/assets/app.abc123.js",
			headers:         map[string]string{"Accept-Encoding": "gzip, deflate"},
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        string(f.jsGzBody),
			wantContentType: "javascript",
			wantEncoding:    "gzip",
			wantVary:        true,
		},
		{
			name:            "js without gz file is served plain",
			method:          http.MethodGet,
			target:          "/assets/no-gzip.js",
			headers:         map[string]string{"Accept-Encoding": "gzip"},
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        `console.log("plain");`,
			wantContentType: "javascript",
		},
		{
			name:            "css is immutable",
			method:          http.MethodGet,
			target:          "/assets/style.css",
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        `body { color: red; }`,
			wantContentType: "text/css",
		},
		{
			name:            "svg is immutable",
			method:          http.MethodGet,
			target:          "/assets/logo.svg",
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
			wantContentType: "image/svg+xml",
		},
		{
			name:            "jpg is immutable",
			method:          http.MethodGet,
			target:          "/assets/photo.jpg",
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        "fake-jpg",
			wantContentType: "image/jpeg",
		},
		{
			name:            "json is no-cache",
			method:          http.MethodGet,
			target:          "/assets/data.json",
			wantStatus:      http.StatusOK,
			wantCache:       "no-cache",
			wantBody:        `{"ok":true}`,
			wantContentType: "application/json",
		},
		{
			name:            "path with spaces and unicode",
			method:          http.MethodGet,
			target:          "/assets/" + url.PathEscape("my file ü.js"),
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        "unicode",
			wantContentType: "javascript",
		},
		{
			name:            "head returns headers without body",
			method:          http.MethodHead,
			target:          "/assets/app.abc123.js",
			wantStatus:      http.StatusOK,
			wantCache:       "public, max-age=31536000, immutable",
			wantBody:        "",
			wantContentType: "javascript",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doStaticRequest(r, tc.method, tc.target, tc.headers)
			require.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, tc.wantBody, rec.Body.String())
			assert.Equal(t, tc.wantCache, rec.Header().Get("Cache-Control"))
			assert.Contains(t, rec.Header().Get("Content-Type"), tc.wantContentType)
			assert.Equal(t, tc.wantEncoding, rec.Header().Get("Content-Encoding"))
			if tc.wantVary {
				assert.Contains(t, rec.Header().Get("Vary"), "Accept-Encoding")
			}
		})
	}
}

func TestStaticServer_PublicFiles(t *testing.T) {
	f := newStaticFixture(t)
	r := newStaticRouter(t, f.workDir)

	t.Run("public image", func(t *testing.T) {
		rec := doStaticRequest(r, http.MethodGet, "/public/file.png", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "fake-png", rec.Body.String())
		assert.Equal(t, "public, max-age=3600", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Header().Get("Content-Type"), "image/png")
	})

	t.Run("public icon", func(t *testing.T) {
		rec := doStaticRequest(r, http.MethodGet, "/public/favicon.ico", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "fake-ico", rec.Body.String())
		assert.Equal(t, "public, max-age=3600", rec.Header().Get("Cache-Control"))
	})

	t.Run("public manifest is no-cache", func(t *testing.T) {
		rec := doStaticRequest(r, http.MethodGet, "/public/site.webmanifest", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, `{"name":"koito"}`, rec.Body.String())
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	})

	t.Run("missing public file is not SPA fallback", func(t *testing.T) {
		rec := doStaticRequest(r, http.MethodGet, "/public/missing.png", nil)
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), staticIndex)
	})
}

func TestStaticServer_PathTraversal(t *testing.T) {
	f := newStaticFixture(t)
	r := newStaticRouter(t, f.workDir)

	cases := []struct {
		name   string
		target string
	}{
		{name: "build parent", target: "/../secret.txt"},
		{name: "build encoded dots", target: "/%2e%2e/secret.txt"},
		{name: "build encoded slash", target: "/..%2fsecret.txt"},
		{name: "build nested parent", target: "/assets/../../secret.txt"},
		{name: "build nested encoded dots", target: "/assets/%2e%2e/%2e%2e/secret.txt"},
		{name: "build encoded backslash", target: "/..%5csecret.txt"},
		{name: "build workdir parent", target: "/../../../../secret.txt"},
		{name: "build null byte", target: "/assets/app.abc123.js%00.txt"},
		{name: "public parent", target: "/public/../secret.txt"},
		{name: "public encoded dots", target: "/public/%2e%2e/secret.txt"},
		{name: "public encoded slash", target: "/public/..%2fsecret.txt"},
		{name: "public encoded backslash", target: "/public/..%5csecret.txt"},
		{name: "public fully encoded", target: "/public/%2e%2e%2fsecret.txt"},
		{name: "public workdir parent", target: "/public/../../../../secret.txt"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doStaticRequest(r, http.MethodGet, tc.target, nil)
			assert.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, rec.Code)
			assert.NotContains(t, rec.Body.String(), staticSecret)
		})
	}
}
