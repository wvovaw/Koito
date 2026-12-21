package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func DeleteAlbumHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteAlbumHandler: Received request to delete album")

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteAlbumHandler: Invalid album id")
			return err
		}

		l.Debug().Msgf("DeleteAlbumHandler: Deleting album with ID %d", albumID)

		err = svc.DeleteAlbum(ctx, albumID)
		if err != nil {
			l.Err(err).Msg("DeleteAlbumHandler: Failed to delete album")
			return mutationError(err, "album not found", "album conflict", "failed to delete album")
		}

		l.Debug().Msgf("DeleteAlbumHandler: Successfully deleted album with ID %d", albumID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// DeleteAlbumAliasHandler deletes an alias for a given album.
func DeleteAlbumAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteAlbumAliasHandler: Invalid album id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("DeleteArtistAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.DeleteAlbumAlias(ctx, albumID, body.Alias); err != nil {
			l.Error().Err(err).Msg("DeleteAlbumAliasHandler: Failed to delete album alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to delete alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
