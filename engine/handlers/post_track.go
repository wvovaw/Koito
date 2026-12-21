package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// CreateTrackAliasHandler creates a new alias for a given track.
func CreateTrackAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("CreateTrackAliasHandler: Invalid track id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("CreateTrackAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.CreateTrackAlias(ctx, trackID, body.Alias); err != nil {
			l.Error().Err(err).Msg("CreateTrackAliasHandler: Failed to save track alias")
			return mutationError(err, "track not found", "alias conflict", "failed to save alias")
		}

		w.WriteHeader(http.StatusCreated)
		return nil
	})
}

// AddTrackArtistsHandler adds artists to a given track.
func AddTrackArtistsHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("AddTrackArtistsHandler: Invalid track id")
			return err
		}

		body, err := decodeBody[struct {
			Artists []int32 `json:"artist_ids"`
		}](r, "artist_ids must be provided")
		if err != nil || len(body.Artists) == 0 {
			l.Debug().Msg("AddTrackArtistsHandler: Invalid or missing artist_ids in request body")
			return httperr.BadRequest("artist_ids must be provided")
		}

		if err = svc.AddTrackArtists(ctx, trackID, body.Artists); err != nil {
			l.Error().Err(err).Msg("AddTrackArtistsHandler: Failed to add artists to track")
			return mutationError(err, "track not found", "track conflict", "failed to add artists to track")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
