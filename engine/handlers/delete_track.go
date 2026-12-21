package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func DeleteTrackHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteTrackHandler: Received request to delete track")

		trackID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteTrackHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("DeleteTrackHandler: Deleting track with ID %d", trackID)

		err = svc.DeleteTrack(ctx, trackID)
		if err != nil {
			l.Err(err).Msg("DeleteTrackHandler: Failed to delete track")
			writeMutationError(w, err, "track not found", "track conflict", "failed to delete track")
			return
		}

		l.Debug().Msgf("DeleteTrackHandler: Successfully deleted track with ID %d", trackID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// DeleteTrackAliasHandler deletes an alias for a given track.
func DeleteTrackAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteTrackAliasHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Alias string `json:"alias"`
		}](r)
		if err != nil || body.Alias == "" {
			l.Debug().Msg("DeleteArtistAliasHandler: Invalid or missing alias in request body")
			utils.WriteError(w, "alias must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.DeleteTrackAlias(ctx, trackID, body.Alias); err != nil {
			l.Error().Err(err).Msg("DeleteTrackAliasHandler: Failed to delete track alias")
			writeMutationError(w, err, "alias not found", "alias conflict", "failed to delete alias")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// DeleteTrackArtistHandler removes an artist from a given track.
func DeleteTrackArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("RemoveTrackArtistHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		artistID, err := utils.ParseIDParam(r, "artist_id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("RemoveTrackArtistHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		if err = svc.DeleteTrackArtist(ctx, trackID, artistID); err != nil {
			l.Error().Err(err).Msg("RemoveTrackArtistHandler: Failed to remove artist from track")
			writeMutationError(w, err, "track not found", "track conflict", "failed to remove artist from track")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
