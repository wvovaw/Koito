package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func GetArtistResolutionCandidatesHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		id, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistResolutionCandidatesHandler: Invalid artist id")
			return err
		}

		candidates, fetchedAt, err := svc.GetArtistResolutionCandidates(ctx, id)
		if err != nil {
			l.Err(err).Msgf("GetArtistResolutionCandidatesHandler: Failed to retrieve candidates for artist with ID %d", id)
			if errors.Is(err, application.ErrNotFound) {
				return httperr.NotFound("artist with specified id could not be found")
			}
			return httperr.Internal("failed to retrieve resolution candidates")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapArtistResolutionCandidates(candidates, fetchedAt))
		return nil
	})
}
