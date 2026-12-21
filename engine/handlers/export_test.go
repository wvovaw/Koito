package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/models"
)

// exportTestResponseWriter defers the implicit 200 until the handler returns,
// so a status written after streamed output is still observable.
type exportTestResponseWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newExportTestResponseWriter() *exportTestResponseWriter {
	return &exportTestResponseWriter{header: make(http.Header)}
}

func (w *exportTestResponseWriter) Header() http.Header {
	return w.header
}

func (w *exportTestResponseWriter) Write(p []byte) (int, error) {
	return w.body.Write(p)
}

func (w *exportTestResponseWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *exportTestResponseWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

type exportTestService struct {
	export func(ctx context.Context, user *models.User, out io.Writer) error
}

func (s exportTestService) ExportData(ctx context.Context, user *models.User, out io.Writer) error {
	return s.export(ctx, user, out)
}

func TestExportHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		svc := exportTestService{export: func(context.Context, *models.User, io.Writer) error {
			t.Error("export must not be called without a user")
			return errors.New("must not be called")
		}}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		w := newExportTestResponseWriter()

		handlers.ExportHandler(svc).ServeHTTP(w, req)

		require.Equal(t, http.StatusUnauthorized, w.statusCode())
		assert.Empty(t, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
		var body struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(w.body.Bytes(), &body))
		assert.NotEmpty(t, body.Error)
	})

	t.Run("returns export with download headers", func(t *testing.T) {
		expected := application.KoitoExport{
			Version:    "1",
			ExportedAt: time.Unix(1700000000, 0).UTC(),
			User:       "alice",
			Listens: []application.KoitoListen{{
				ListenedAt: time.Unix(1700000000, 0).UTC(),
				Client:     "web",
				Track: application.KoitoTrack{
					Duration: 123,
					Aliases:  []models.Alias{{Alias: "Track", Source: "Canonical", Primary: true}},
				},
			}},
		}
		data, err := json.Marshal(expected)
		require.NoError(t, err)
		svc := exportTestService{export: func(_ context.Context, user *models.User, out io.Writer) error {
			assert.Equal(t, "alice", user.Username)
			assert.Equal(t, int32(1), user.ID)
			_, err := out.Write(data)
			return err
		}}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(svc).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.statusCode())
		assert.Equal(t, `attachment; filename="koito_export.json"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

		var got application.KoitoExport
		require.NoError(t, json.Unmarshal(w.body.Bytes(), &got))
		assert.Equal(t, expected, got)
	})

	t.Run("store error before output returns 500 without export headers", func(t *testing.T) {
		svc := exportTestService{export: func(context.Context, *models.User, io.Writer) error {
			return errors.New("store failure")
		}}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(svc).ServeHTTP(w, req)

		require.Equal(t, http.StatusInternalServerError, w.statusCode())
		assert.Empty(t, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
		var body struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(w.body.Bytes(), &body))
		assert.NotEmpty(t, body.Error)
		assert.NotContains(t, w.body.String(), "store failure")
	})

	t.Run("error after streaming starts does not overwrite response", func(t *testing.T) {
		svc := exportTestService{export: func(_ context.Context, _ *models.User, out io.Writer) error {
			_, err := out.Write([]byte(`{"partial":true`))
			return err
		}}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(svc).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.statusCode())
		assert.Equal(t, `attachment; filename="koito_export.json"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, `{"partial":true`, w.body.String())
	})

	t.Run("store error after streaming starts aborts without error body", func(t *testing.T) {
		svc := exportTestService{export: func(_ context.Context, _ *models.User, out io.Writer) error {
			_, err := out.Write([]byte(`{"partial":true`))
			require.NoError(t, err)
			return errors.New("stream failed")
		}}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(svc).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.statusCode())
		assert.Equal(t, `attachment; filename="koito_export.json"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, `{"partial":true`, w.body.String())
	})
}
