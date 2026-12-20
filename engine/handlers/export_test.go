package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/export"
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

type exportTestStore struct {
	items []*db.ExportItem
	err   error
}

func (s exportTestStore) GetExportPage(_ context.Context, opts db.GetExportPageOpts) ([]*db.ExportItem, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []*db.ExportItem
	for _, item := range s.items {
		if item.UserID != opts.UserID {
			continue
		}
		after := item.ListenedAt.After(opts.ListenedAt)
		sameTimeNextTrack := item.ListenedAt.Equal(opts.ListenedAt) && item.TrackID > opts.TrackID
		if after || sameTimeNextTrack {
			out = append(out, item)
		}
	}
	return out, nil
}

func TestExportHandler(t *testing.T) {
	t.Run("unauthorized without user", func(t *testing.T) {
		store := exportTestStore{err: errors.New("store must not be called")}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		w := newExportTestResponseWriter()

		handlers.ExportHandler(store).ServeHTTP(w, req)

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
		client := "web"
		store := exportTestStore{items: []*db.ExportItem{{
			UserID:        1,
			ListenedAt:    time.Unix(1700000000, 0).UTC(),
			TrackID:       1,
			Client:        &client,
			TrackDuration: 123,
			TrackAliases:  []models.Alias{{Alias: "Track", Source: "Canonical", Primary: true}},
			ReleaseAliases: []models.Alias{
				{Alias: "Album", Source: "Canonical", Primary: true},
			},
			Artists: []models.ArtistWithFullAliases{{
				ID:      1,
				Name:    "Artist",
				Aliases: []models.Alias{{Alias: "Artist", Source: "Canonical", Primary: true}},
			}},
		}}}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(store).ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.statusCode())
		assert.Equal(t, `attachment; filename="koito_export.json"`, w.Header().Get("Content-Disposition"))
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

		var got export.KoitoExport
		require.NoError(t, json.Unmarshal(w.body.Bytes(), &got))
		assert.Equal(t, "1", got.Version)
		assert.Equal(t, "alice", got.User)
		require.Len(t, got.Listens, 1)
		assert.Equal(t, "web", got.Listens[0].Client)
		assert.Equal(t, 123, got.Listens[0].Track.Duration)
		assert.True(t, got.Listens[0].ListenedAt.Equal(time.Unix(1700000000, 0)))
	})

	t.Run("store error before output returns 500 without export headers", func(t *testing.T) {
		store := exportTestStore{err: errors.New("store failure")}
		user := &models.User{ID: 1, Username: "alice"}
		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
		w := newExportTestResponseWriter()

		handlers.ExportHandler(store).ServeHTTP(w, req)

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
}
