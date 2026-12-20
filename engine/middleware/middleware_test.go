package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
)

func TestGenerateRequestID(t *testing.T) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	seen := map[string]bool{}
	for range 100 {
		id := middleware.GenerateRequestID()
		require.Len(t, id, 8)
		for _, r := range id {
			assert.True(t, strings.ContainsRune(alphabet, r), "unexpected character %q", r)
		}
		assert.False(t, seen[id], "duplicate request id %q", id)
		seen[id] = true
	}
}

func TestWithRequestID(t *testing.T) {
	var gotID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = middleware.GetRequestID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/apis/web/v1/stats", nil)
	middleware.WithRequestID(next).ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	id := rec.Header().Get("X-Request-ID")
	require.Len(t, id, 8)
	assert.Equal(t, id, gotID)
	assert.Empty(t, middleware.GetRequestID(context.Background()))
}

func TestRequestIDHook(t *testing.T) {
	var buf bytes.Buffer
	base := zerolog.New(&buf).Hook(middleware.RequestIDHook{})

	var ctx context.Context
	var seenID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx = r.Context()
		seenID = middleware.GetRequestID(ctx)
		w.WriteHeader(http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	middleware.WithRequestID(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	require.NotEmpty(t, seenID)

	base.Info().Ctx(ctx).Msg("with request id")
	assert.Contains(t, buf.String(), `"request_id":"`+seenID+`"`)

	buf.Reset()
	base.Info().Ctx(context.Background()).Msg("without request id")
	assert.NotContains(t, buf.String(), `"request_id"`)
}

func TestLogger(t *testing.T) {
	t.Run("injects request id, logs query and filters password", func(t *testing.T) {
		var buf bytes.Buffer
		base := zerolog.New(&buf).Level(zerolog.DebugLevel)
		var gotLogger *zerolog.Logger
		var gotID string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotLogger = logger.FromContext(r.Context())
			gotID = middleware.GetRequestID(r.Context())
			l := logger.FromContext(r.Context())
			l.Debug().Msg("inside handler")
			w.WriteHeader(http.StatusNoContent)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/apis/web/v1/stats?period=day&PaSsWoRd=secret&q=x", nil)
		middleware.WithRequestID(middleware.Logger(&base)(next)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		require.NotNil(t, gotLogger)
		assert.NotEmpty(t, gotID)
		out := buf.String()
		assert.Contains(t, out, gotID)
		assert.Contains(t, out, "query.period")
		assert.Contains(t, out, "query.q")
		assert.NotContains(t, out, "secret")
		assert.NotContains(t, out, "PaSsWoRd")
		assert.Contains(t, out, "inside handler")
		assert.Contains(t, out, "Received GET /apis/web/v1/stats - Responded with 204")
	})

	t.Run("non api path is logged too", func(t *testing.T) {
		var buf bytes.Buffer
		base := zerolog.New(&buf).Level(zerolog.DebugLevel)
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/public/logo.png", nil)
		middleware.Logger(&base)(next).ServeHTTP(rec, req)

		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Contains(t, buf.String(), "Received GET /public/logo.png")
	})

	t.Run("panic is recovered as json 500", func(t *testing.T) {
		var buf bytes.Buffer
		base := zerolog.New(&buf).Level(zerolog.DebugLevel)
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/apis/web/v1/stats", nil)
		middleware.WithRequestID(middleware.Logger(&base)(next)).ServeHTTP(rec, req)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var body struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, http.StatusText(http.StatusInternalServerError), body.Error)
		assert.Contains(t, buf.String(), "log system error")
		assert.Contains(t, buf.String(), "boom")
	})
}
