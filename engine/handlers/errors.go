package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/transport/http/httperr"
	"github.com/gabehf/koito/internal/utils"
)

// mutationError maps typed repository/application errors to HTTP errors while
// keeping unexpected failures generic.
func mutationError(err error, notFound, conflict, fallback string) error {
	switch {
	case errors.Is(err, application.ErrNotFound):
		return httperr.NotFound(notFound)
	case errors.Is(err, application.ErrConflict):
		return httperr.Conflict(conflict)
	default:
		return httperr.Internal(fallback)
	}
}

// decodeBody decodes a JSON request body, mapping malformed input to HTTP 400.
func decodeBody[T any](r *http.Request, invalidMessage string) (T, error) {
	body, err := utils.DecodeBody[T](r)
	if err != nil {
		return body, httperr.BadRequest(invalidMessage)
	}
	return body, nil
}

// parseIDParam parses a path ID parameter, mapping invalid input to HTTP 400.
func parseIDParam(r *http.Request, param, invalidMessage string) (int32, error) {
	id, err := utils.ParseIDParam(r, param)
	if err != nil {
		return 0, httperr.BadRequest(invalidMessage)
	}
	return id, nil
}
