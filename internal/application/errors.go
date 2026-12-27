package application

import (
	"errors"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

var (
	ErrNotFound                  = db.ErrNotFound
	ErrConflict                  = db.ErrConflict
	ErrInvalidInput              = db.ErrInvalidInput
	ErrMusicBrainzArtistNotFound = errors.New("musicbrainz artist not found")
)

type ArtistMbidConflictError struct {
	Artist *models.Artist
}

func (e *ArtistMbidConflictError) Error() string {
	return "musicbrainz id already in use"
}

func (e *ArtistMbidConflictError) Unwrap() error {
	return ErrConflict
}
