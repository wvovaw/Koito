package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type ReplaceImageResponse struct {
	Success bool   `json:"success"`
	Image   string `json:"image"`
	Message string `json:"message,omitempty"`
}

// ReplaceArtistImageHandler replaces the image for a given artist.
func ReplaceArtistImageHandler(images *application.ImageService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("ReplaceArtistImageHandler: Invalid artist id")
			return err
		}

		input, closer := imageInputFromRequest(r)
		if closer != nil {
			defer func() { _ = closer.Close() }()
		}

		result, err := images.ReplaceArtistImage(ctx, artistID, input)
		if err != nil {
			l.Err(err).Msg("ReplaceArtistImageHandler: Artist image could not be replaced")
			return imageServiceError(err)
		}

		httperr.WriteJSON(w, http.StatusOK, ReplaceImageResponse{Success: true, Image: result.ID.String()})
		return nil
	})
}

// ReplaceAlbumImageHandler replaces the image for a given album.
func ReplaceAlbumImageHandler(images *application.ImageService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("ReplaceAlbumImageHandler: Invalid album id")
			return err
		}

		input, closer := imageInputFromRequest(r)
		if closer != nil {
			defer func() { _ = closer.Close() }()
		}

		result, err := images.ReplaceAlbumImage(ctx, albumID, input)
		if err != nil {
			l.Err(err).Msg("ReplaceAlbumImageHandler: Album image could not be replaced")
			return imageServiceError(err)
		}

		httperr.WriteJSON(w, http.StatusOK, ReplaceImageResponse{Success: true, Image: result.ID.String()})
		return nil
	})
}

func imageInputFromRequest(r *http.Request) (application.ImageInput, io.Closer) {
	if fileURL := r.FormValue("image_url"); fileURL != "" {
		return application.ImageInput{URL: fileURL}, nil
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		return application.ImageInput{}, nil
	}
	return application.ImageInput{File: file}, file
}

func imageServiceError(err error) error {
	var imageErr *application.ImageError
	if errors.As(err, &imageErr) {
		if imageErr.Internal {
			return httperr.Internal(imageErr.Message)
		}
		return httperr.BadRequest(imageErr.Message)
	}
	return httperr.Internal("internal server error")
}
