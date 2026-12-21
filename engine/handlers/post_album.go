package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// CreateAlbumAliasHandler creates a new alias for a given album.
func CreateAlbumAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("CreateAlbumAliasHandler: Invalid album id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("CreateAlbumAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.CreateAlbumAlias(ctx, albumID, body.Alias); err != nil {
			l.Error().Err(err).Msg("CreateAlbumAliasHandler: Failed to save album alias")
			return mutationError(err, "album not found", "alias conflict", "failed to save alias")
		}

		w.WriteHeader(http.StatusCreated)
		return nil
	})
}
