package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

// CreateTrackAliasHandler creates a new alias for a given track.
func CreateTrackAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("CreateTrackAliasHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Alias string `json:"alias"`
		}](r)
		if err != nil || body.Alias == "" {
			l.Debug().Msg("CreateTrackAliasHandler: Invalid or missing alias in request body")
			utils.WriteError(w, "alias must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.CreateTrackAlias(ctx, trackID, body.Alias); err != nil {
			l.Error().Err(err).Msg("CreateTrackAliasHandler: Failed to save track alias")
			writeMutationError(w, err, "track not found", "alias conflict", "failed to save alias")
			return
		}

		w.WriteHeader(http.StatusCreated)
	}
}

// AddTrackArtistsHandler adds artists to a given track.
func AddTrackArtistsHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("AddTrackArtistsHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Artists []int32 `json:"artist_ids"`
		}](r)
		if err != nil || len(body.Artists) == 0 {
			l.Debug().Msg("AddTrackArtistsHandler: Invalid or missing artist_ids in request body")
			utils.WriteError(w, "artist_ids must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.AddTrackArtists(ctx, trackID, body.Artists); err != nil {
			l.Error().Err(err).Msg("AddTrackArtistsHandler: Failed to add artists to track")
			writeMutationError(w, err, "track not found", "track conflict", "failed to add artists to track")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
