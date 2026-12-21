package handlers_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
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
