// Package httperr centralizes HTTP error mapping and JSON response writing.
package httperr

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

// Error is a transport error with a client-safe message and HTTP status.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	return e.Message
}

func New(status int, message string) error {
	return &Error{Status: status, Message: message}
}

func BadRequest(message string) error {
	return New(http.StatusBadRequest, message)
}

func Unauthorized() error {
	return New(http.StatusUnauthorized, "unauthorized")
}

func Forbidden(message string) error {
	return New(http.StatusForbidden, message)
}

func NotFound(message string) error {
	return New(http.StatusNotFound, message)
}

func Conflict(message string) error {
	return New(http.StatusConflict, message)
}

func Internal(message string) error {
	if message == "" {
		message = http.StatusText(http.StatusInternalServerError)
	}
	return New(http.StatusInternalServerError, message)
}

// WriteJSON writes a JSON response with the content type set before the status.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// WriteJSONBytes writes a pre-encoded JSON response with the content type set
// before the status. It is used by endpoints with a fixed legacy body shape.
func WriteJSONBytes(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// Write writes the unified {"error": ...} JSON error response.
func Write(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, dto.ErrorFromMessage(message))
}

// WriteError maps typed transport/application errors to HTTP responses.
// Unknown errors never expose their internal message; fallback is used instead.
func WriteError(w http.ResponseWriter, err error, fallback string) {
	var apiErr *Error
	switch {
	case errors.As(err, &apiErr):
		Write(w, apiErr.Status, apiErr.Message)
	case errors.Is(err, application.ErrNotFound):
		Write(w, http.StatusNotFound, "not found")
	case errors.Is(err, application.ErrConflict):
		Write(w, http.StatusConflict, "conflict")
	case errors.Is(err, application.ErrInvalidInput):
		Write(w, http.StatusBadRequest, "invalid input")
	default:
		Write(w, http.StatusInternalServerError, fallback)
	}
}
