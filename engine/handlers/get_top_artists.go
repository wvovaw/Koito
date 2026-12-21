package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

func GetTopArtistsHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetTopArtistsHandler: Received request to retrieve top artists")

		opts, err := OptsFromRequest(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		l.Debug().Msgf("GetTopArtistsHandler: Retrieving top artists with options: %+v", opts)

		artists, err := svc.GetTopArtists(ctx, opts)
		if err != nil {
			l.Err(err).Msg("GetTopArtistsHandler: Failed to retrieve top artists")
			utils.WriteError(w, "failed to get artists", http.StatusBadRequest)
			return
		}

		l.Debug().Msg("GetTopArtistsHandler: Successfully retrieved top artists")
		utils.WriteJSON(w, http.StatusOK, dto.MapPaginatedArtists(artists))
	}
}
