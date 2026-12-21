package middleware

import (
	"net/http"

	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// ErrorHandler adapts an error-returning handler into a standard http.HandlerFunc,
// writing the centralized JSON error response when the handler returns an error.
func ErrorHandler(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			httperr.WriteError(w, err, "internal server error")
		}
	}
}
