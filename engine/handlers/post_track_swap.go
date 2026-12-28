package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
	"github.com/gabehf/koito/internal/utils"
)

type swapTrackRequest struct {
	ClearMBID *bool `json:"clear_mbid"`
}

func SwapTrackTitleArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SwapTrackTitleArtistHandler: Invalid track id")
			return err
		}

		body, err := utils.DecodeBody[swapTrackRequest](r)
		if err != nil && !errors.Is(err, io.EOF) {
			l.Debug().AnErr("error", err).Msg("SwapTrackTitleArtistHandler: Invalid request body")
			return httperr.BadRequest("invalid request body")
		}
		clearMBID := true
		if body.ClearMBID != nil {
			clearMBID = *body.ClearMBID
		}

		if err := svc.SwapTrackTitleArtist(ctx, trackID, clearMBID); err != nil {
			l.Error().Err(err).Msg("SwapTrackTitleArtistHandler: Failed to swap track title and artist")
			if errors.Is(err, application.ErrInvalidInput) {
				return httperr.BadRequest("track needs a primary title and a different primary artist")
			}
			return mutationError(err, "track not found", "track conflict", "failed to swap track title and artist")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
