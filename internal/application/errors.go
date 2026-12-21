package application

import "github.com/gabehf/koito/internal/db"

// Transport-facing aliases for the repository sentinel errors. Handlers use
// the application sentinels so they never import the storage package.
var (
	// ErrNotFound mirrors the repository not-found sentinel for transport callers.
	ErrNotFound = db.ErrNotFound
	// ErrConflict mirrors the repository conflict sentinel for transport callers.
	ErrConflict = db.ErrConflict
	// ErrInvalidInput mirrors the repository validation sentinel for transport callers.
	ErrInvalidInput = db.ErrInvalidInput
)
