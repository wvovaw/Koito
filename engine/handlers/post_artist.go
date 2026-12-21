package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// CreateArtistAliasHandler creates a new alias for a given artist.
func CreateArtistAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("CreateArtistAliasHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			if err != nil {
				l.Debug().AnErr("error", err).Msg("Error decoding request body")
			}
			l.Debug().Msg("CreateArtistAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.CreateArtistAlias(ctx, artistID, body.Alias); err != nil {
			l.Error().Err(err).Msg("CreateArtistAliasHandler: Failed to save artist alias")
			return mutationError(err, "artist not found", "alias conflict", "failed to save alias")
		}

		w.WriteHeader(http.StatusCreated)
		return nil
	})
}
