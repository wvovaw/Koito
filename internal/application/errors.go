package application

import "github.com/gabehf/koito/internal/db"

var (
	ErrNotFound     = db.ErrNotFound
	ErrConflict     = db.ErrConflict
	ErrInvalidInput = db.ErrInvalidInput
)
