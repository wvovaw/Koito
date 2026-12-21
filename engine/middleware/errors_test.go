package middleware_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func TestErrorHandler(t *testing.T) {
	t.Run("typed error is mapped to json", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h := middleware.ErrorHandler(func(http.ResponseWriter, *http.Request) error {
			return httperr.BadRequest("invalid request body")
		})

		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x", nil))

		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var body struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "invalid request body", body.Error)
	})

	t.Run("unknown error hides internal details", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h := middleware.ErrorHandler(func(http.ResponseWriter, *http.Request) error {
			return errors.New("secret detail")
		})

		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotContains(t, rec.Body.String(), "secret detail")
		assert.Contains(t, rec.Body.String(), "internal server error")
	})

	t.Run("nil error leaves response untouched", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h := middleware.ErrorHandler(func(w http.ResponseWriter, _ *http.Request) error {
			w.WriteHeader(http.StatusNoContent)
			return nil
		})

		h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/x", nil))

		require.Equal(t, http.StatusNoContent, rec.Code)
		assert.Empty(t, rec.Body.String())
	})
}
