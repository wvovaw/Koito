package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func DeleteArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteArtistHandler: Received request to delete artist")

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteArtistHandler: Invalid artist id")
			return err
		}

		l.Debug().Msgf("DeleteArtistHandler: Deleting artist with ID %d", artistID)

		err = svc.DeleteArtist(ctx, artistID)
		if err != nil {
			l.Err(err).Msg("DeleteArtistHandler: Failed to delete artist")
			return mutationError(err, "artist not found", "artist conflict", "failed to delete artist")
		}

		l.Debug().Msgf("DeleteArtistHandler: Successfully deleted artist with ID %d", artistID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// DeleteArtistAliasHandler deletes an alias for a given artist.
func DeleteArtistAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteArtistAliasHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("DeleteArtistAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.DeleteArtistAlias(ctx, artistID, body.Alias); err != nil {
			l.Error().Err(err).Msg("DeleteArtistAliasHandler: Failed to delete artist alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to delete alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
