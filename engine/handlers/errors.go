package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/utils"
)

// writeMutationError maps typed repository/application errors to HTTP
// responses while keeping unexpected failures generic.
func writeMutationError(w http.ResponseWriter, err error, notFound, conflict, fallback string) {
	switch {
	case errors.Is(err, application.ErrNotFound):
		utils.WriteError(w, notFound, http.StatusNotFound)
	case errors.Is(err, application.ErrConflict):
		utils.WriteError(w, conflict, http.StatusConflict)
	default:
		utils.WriteError(w, fallback, http.StatusInternalServerError)
	}
}
