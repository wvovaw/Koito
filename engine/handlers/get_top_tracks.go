package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func GetTopTracksHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetTopTracksHandler: Received request to retrieve top tracks")

		opts, err := OptsFromRequest(r)
		if err != nil {
			return err
		}
		l.Debug().Msgf("GetTopTracksHandler: Retrieving top tracks with options: %+v", opts)

		tracks, err := svc.GetTopTracks(ctx, opts)
		if err != nil {
			l.Err(err).Msg("GetTopTracksHandler: Failed to retrieve top tracks")
			return httperr.Internal("failed to get tracks")
		}

		l.Debug().Msg("GetTopTracksHandler: Successfully retrieved top tracks")
		httperr.WriteJSON(w, http.StatusOK, dto.MapPaginatedTracks(tracks))
		return nil
	})
}
