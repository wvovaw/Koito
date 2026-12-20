package db

import "errors"

var (
	// ErrNotFound is returned by Store methods when a queried row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidInput is returned when caller-provided data fails validation.
	ErrInvalidInput = errors.New("invalid input")
	// ErrConflict is returned when a write conflicts with existing data.
	ErrConflict = errors.New("conflict")
)
