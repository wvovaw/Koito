package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

type ReplaceImageResponse struct {
	Success bool   `json:"success"`
	Image   string `json:"image"`
	Message string `json:"message,omitempty"`
}

// ReplaceArtistImageHandler replaces the image for a given artist.
func ReplaceArtistImageHandler(images *application.ImageService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("ReplaceArtistImageHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		input, closer := imageInputFromRequest(r)
		if closer != nil {
			defer func() { _ = closer.Close() }()
		}

		result, err := images.ReplaceArtistImage(ctx, artistID, input)
		if err != nil {
			l.Err(err).Msg("ReplaceArtistImageHandler: Artist image could not be replaced")
			writeImageServiceError(w, err)
			return
		}

		utils.WriteJSON(w, http.StatusOK, ReplaceImageResponse{Success: true, Image: result.ID.String()})
	}
}

// ReplaceAlbumImageHandler replaces the image for a given album.
func ReplaceAlbumImageHandler(images *application.ImageService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("ReplaceAlbumImageHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		input, closer := imageInputFromRequest(r)
		if closer != nil {
			defer func() { _ = closer.Close() }()
		}

		result, err := images.ReplaceAlbumImage(ctx, albumID, input)
		if err != nil {
			l.Err(err).Msg("ReplaceAlbumImageHandler: Album image could not be replaced")
			writeImageServiceError(w, err)
			return
		}

		utils.WriteJSON(w, http.StatusOK, ReplaceImageResponse{Success: true, Image: result.ID.String()})
	}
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

func writeImageServiceError(w http.ResponseWriter, err error) {
	var imageErr *application.ImageError
	if errors.As(err, &imageErr) {
		status := http.StatusBadRequest
		if imageErr.Internal {
			status = http.StatusInternalServerError
		}
		utils.WriteError(w, imageErr.Message, status)
		return
	}
	utils.WriteError(w, err.Error(), http.StatusInternalServerError)
}
