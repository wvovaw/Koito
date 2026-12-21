package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db"
)

func TestUnifiedErrorResponseContract(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		method     string
		target     string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid query parameter",
			handler:    handlers.GetTopArtistsHandler(newTestAnalyticsService(&readHandlersTestRepo{}, nil, nil)),
			method:     http.MethodGet,
			target:     "/top/artists?limit=0",
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid limit parameter",
		},
		{
			name:       "malformed request body",
			handler:    handlers.MergeArtistsHandler(newTestCatalogService(okMergeStore{}, nil)),
			method:     http.MethodPost,
			target:     "/artist/1/merge",
			body:       "{broken",
			wantStatus: http.StatusBadRequest,
			wantError:  "request body is invalid or missing",
		},
		{
			name:       "missing required body field",
			handler:    handlers.MergeArtistsHandler(newTestCatalogService(okMergeStore{}, nil)),
			method:     http.MethodPost,
			target:     "/artist/1/merge",
			body:       "{}",
			wantStatus: http.StatusBadRequest,
			wantError:  "merge_from_id is invalid or missing",
		},
		{
			name:       "store error hides internal details",
			handler:    handlers.GetListensHandler(newTestAnalyticsService(&readHandlersTestRepo{listensErr: errors.New("secret detail")}, nil, nil)),
			method:     http.MethodGet,
			target:     "/listens",
			wantStatus: http.StatusInternalServerError,
			wantError:  "failed to get listens",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)

			require.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.True(t, json.Valid(rec.Body.Bytes()))
			assert.NotContains(t, rec.Body.String(), "secret detail")
			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tc.wantError, body["error"])
			assert.Len(t, body, 1)
		})
	}
}

func TestNotFoundAndConflictErrorResponses(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		r := chi.NewRouter()
		r.Patch("/redirects/{id}", handlers.UpdateTrackRedirectHandler(newTestCatalogService(newCatalogCRUDStore(t), nil)))

		req := httptest.NewRequest(http.MethodPatch, "/redirects/1", strings.NewReader(`{"enabled":false}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "redirect not found", responseError(t, rec))
	})

	t.Run("conflict", func(t *testing.T) {
		store := newAuthTestStore(t)
		saveAuthTestUser(t, store, "alice", "alicepass123")
		bob := saveAuthTestUser(t, store, "bob", "bobpass123")
		r := chi.NewRouter()
		r.Patch("/user", handlers.UpdateUserHandler(newHandlerAuthService(store)))

		rec := serveAuthRequest(r, newAuthRequest(http.MethodPatch, "/user", `{"username":"alice"}`, bob))
		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "username already taken", responseError(t, rec))
	})
}

func TestWrappedAndContextStoreErrors(t *testing.T) {
	t.Run("wrapped not found maps to 404 without leaking details", func(t *testing.T) {
		repo := &readHandlersTestRepo{artistErr: fmt.Errorf("lookup failed: %w", db.ErrNotFound)}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/artist/1", nil)
		r := chi.NewRouter()
		r.Get("/artist/{id}", handlers.GetArtistHandler(newTestAnalyticsService(repo, nil, nil)))

		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "artist with specified id could not be found", responseError(t, rec))
		assert.NotContains(t, rec.Body.String(), "lookup failed")
	})

	errorCases := []struct {
		name   string
		err    error
		hidden string
	}{
		{name: "wrapped context canceled", err: fmt.Errorf("store: %w", context.Canceled), hidden: "context canceled"},
		{name: "wrapped context deadline", err: fmt.Errorf("store: %w", context.DeadlineExceeded), hidden: "deadline exceeded"},
		{name: "wrapped unknown", err: fmt.Errorf("store: %w", errors.New("secret detail")), hidden: "secret detail"},
	}
	for _, tc := range errorCases {
		t.Run(tc.name+" hides details on 500", func(t *testing.T) {
			repo := &readHandlersTestRepo{topArtistsErr: tc.err}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/top/artists", nil)
			r := chi.NewRouter()
			r.Get("/top/artists", handlers.GetTopArtistsHandler(newTestAnalyticsService(repo, nil, nil)))

			r.ServeHTTP(rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			assert.Equal(t, "failed to get artists", responseError(t, rec))
			assert.NotContains(t, rec.Body.String(), tc.hidden)
			assert.NotContains(t, rec.Body.String(), "store:")
		})
	}
}
