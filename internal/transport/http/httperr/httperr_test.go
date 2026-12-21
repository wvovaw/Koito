package httperr_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func TestWriteError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		fallback   string
		wantStatus int
		wantError  string
	}{
		{name: "bad request", err: httperr.BadRequest("invalid limit parameter"), wantStatus: http.StatusBadRequest, wantError: "invalid limit parameter"},
		{name: "unauthorized", err: httperr.Unauthorized(), wantStatus: http.StatusUnauthorized, wantError: "unauthorized"},
		{name: "forbidden", err: httperr.Forbidden("cross-origin request forbidden"), wantStatus: http.StatusForbidden, wantError: "cross-origin request forbidden"},
		{name: "not found", err: httperr.NotFound("artist not found"), wantStatus: http.StatusNotFound, wantError: "artist not found"},
		{name: "conflict", err: httperr.Conflict("musicbrainz id already in use"), wantStatus: http.StatusConflict, wantError: "musicbrainz id already in use"},
		{name: "internal", err: httperr.Internal("failed to update artist"), wantStatus: http.StatusInternalServerError, wantError: "failed to update artist"},
		{name: "application not found", err: application.ErrNotFound, wantStatus: http.StatusNotFound, wantError: "not found"},
		{name: "application conflict", err: application.ErrConflict, wantStatus: http.StatusConflict, wantError: "conflict"},
		{name: "application invalid input", err: application.ErrInvalidInput, wantStatus: http.StatusBadRequest, wantError: "invalid input"},
		{name: "wrapped transport error", err: fmt.Errorf("outer: %w", httperr.NotFound("missing item")), wantStatus: http.StatusNotFound, wantError: "missing item"},
		{name: "wrapped application not found", err: fmt.Errorf("store: %w", application.ErrNotFound), wantStatus: http.StatusNotFound, wantError: "not found"},
		{name: "wrapped application conflict", err: fmt.Errorf("store: %w", application.ErrConflict), wantStatus: http.StatusConflict, wantError: "conflict"},
		{name: "joined conflict", err: errors.Join(application.ErrConflict, errors.New("hidden detail")), wantStatus: http.StatusConflict, wantError: "conflict"},
		{name: "wrapped application invalid input", err: fmt.Errorf("validate: %w", application.ErrInvalidInput), wantStatus: http.StatusBadRequest, wantError: "invalid input"},
		{name: "context canceled hides details", err: context.Canceled, fallback: "internal server error", wantStatus: http.StatusInternalServerError, wantError: "internal server error"},
		{name: "context deadline hides details", err: context.DeadlineExceeded, fallback: "internal server error", wantStatus: http.StatusInternalServerError, wantError: "internal server error"},
		{name: "unknown error hides details", err: errors.New("secret database detail"), fallback: "internal server error", wantStatus: http.StatusInternalServerError, wantError: "internal server error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			httperr.WriteError(rec, tc.err, tc.fallback)

			require.Equal(t, tc.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.True(t, json.Valid(rec.Body.Bytes()))
			var body struct {
				Error string `json:"error"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tc.wantError, body.Error)
			assert.NotContains(t, rec.Body.String(), "secret database detail")
		})
	}
}

func TestWriteJSONSetsContentTypeBeforeStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	httperr.WriteJSON(rec, http.StatusCreated, map[string]string{"status": "ok"})

	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}
