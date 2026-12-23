package application

import (
	"errors"

	"github.com/gabehf/koito/internal/db"
)

var (
	ErrNotFound                  = db.ErrNotFound
	ErrConflict                  = db.ErrConflict
	ErrInvalidInput              = db.ErrInvalidInput
	ErrMusicBrainzArtistNotFound = errors.New("musicbrainz artist not found")
)
