package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type StatsResponse = dto.StatsResponse

func StatsHandler(svc *application.StatsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("StatsHandler: Received request to retrieve statistics")

		tf, err := TimeframeFromRequest(r)
		if err != nil {
			return err
		}
		resp, err := svc.GetStats(r.Context(), r.URL.Query().Encode(), tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch statistics")
			return httperr.Internal("failed to get statistics")
		}

		l.Debug().Msg("StatsHandler: Successfully fetched statistics")
		httperr.WriteJSON(w, http.StatusOK, dto.MapStatsResponse(resp))
		return nil
	})
}
