package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func DeleteTrackHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteTrackHandler: Received request to delete track")

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteTrackHandler: Invalid track id")
			return err
		}

		l.Debug().Msgf("DeleteTrackHandler: Deleting track with ID %d", trackID)

		err = svc.DeleteTrack(ctx, trackID)
		if err != nil {
			l.Err(err).Msg("DeleteTrackHandler: Failed to delete track")
			return mutationError(err, "track not found", "track conflict", "failed to delete track")
		}

		l.Debug().Msgf("DeleteTrackHandler: Successfully deleted track with ID %d", trackID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// DeleteTrackAliasHandler deletes an alias for a given track.
func DeleteTrackAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteTrackAliasHandler: Invalid track id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("DeleteArtistAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.DeleteTrackAlias(ctx, trackID, body.Alias); err != nil {
			l.Error().Err(err).Msg("DeleteTrackAliasHandler: Failed to delete track alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to delete alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// DeleteTrackArtistHandler removes an artist from a given track.
func DeleteTrackArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("RemoveTrackArtistHandler: Invalid track id")
			return err
		}

		artistID, err := parseIDParam(r, "artist_id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("RemoveTrackArtistHandler: Invalid artist id")
			return err
		}

		if err = svc.DeleteTrackArtist(ctx, trackID, artistID); err != nil {
			l.Error().Err(err).Msg("RemoveTrackArtistHandler: Failed to remove artist from track")
			return mutationError(err, "track not found", "track conflict", "failed to remove artist from track")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
