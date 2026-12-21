package handlers

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func ImageHandler(images *application.ImageService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		imageIdStr := chi.URLParam(r, "image_id")
		filename := chi.URLParam(r, "filename")

		l.Debug().Msgf("ImageHandler: Received request to retrieve image '%s' with id '%s'", filename, imageIdStr)

		imgid, err := uuid.Parse(imageIdStr)
		if err != nil {
			l.Debug().Msgf("ImageHandler: Invalid image id '%s'", imageIdStr)
			return httperr.NotFound("invalid image id")
		}

		result, err := images.GetImage(ctx, imgid, filename)
		if errors.Is(err, application.ErrNotFound) {
			return httperr.NotFound("image not found")
		}
		if err != nil {
			l.Debug().Err(err).Msgf("ImageHandler: Failed to retrieve image %s", imgid.String())
			return httperr.Internal("internal server error")
		}

		if result.DefaultSVG != nil {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(result.DefaultSVG)
			return nil
		}
		if result.Image == nil {
			return httperr.Internal("internal server error")
		}

		l.Debug().Msgf("ImageHandler: Serving image from path '%s'", result.Image.Path)
		w.Header().Set("Content-Type", result.Image.Mime)
		w.Header().Set("Cache-Control", "public, max-age=2592000")
		http.ServeFile(w, r, result.Image.Path)
		return nil
	})
}
