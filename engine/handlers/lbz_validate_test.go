package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/models"
)

func TestLbzValidateTokenHandler(t *testing.T) {
	t.Run("valid user returns validate response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/apis/listenbrainz/1/validate-token", nil)
		ctx := context.WithValue(req.Context(), middleware.UserContextKey, &models.User{ID: 1, Username: "alice"})
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()

		handlers.LbzValidateTokenHandler().ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		require.NotContains(t, rec.Body.String(), `"error"`)
		var response handlers.LbzValidateResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Equal(t, handlers.LbzValidateResponse{
			Code:     http.StatusOK,
			Message:  "Token valid.",
			Valid:    true,
			UserName: "alice",
		}, response)
	})

	t.Run("missing user returns a single 401 error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/apis/listenbrainz/1/validate-token", nil)
		rec := httptest.NewRecorder()

		handlers.LbzValidateTokenHandler().ServeHTTP(rec, req)

		require.Equal(t, http.StatusUnauthorized, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.True(t, json.Valid(rec.Body.Bytes()))
		require.Equal(t, "{\"error\":\"unauthorized\"}\n", rec.Body.String())
	})
}
