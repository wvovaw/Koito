package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

type StatsResponse = dto.StatsResponse

func StatsHandler(svc *application.StatsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("StatsHandler: Received request to retrieve statistics")

		tf, err := TimeframeFromRequest(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := svc.GetStats(r.Context(), r.URL.Query().Encode(), tf)
		if err != nil {
			l.Err(err).Msg("StatsHandler: Failed to fetch statistics")
			utils.WriteError(w, err.Error(), http.StatusInternalServerError)
			return
		}

		l.Debug().Msg("StatsHandler: Successfully fetched statistics")
		utils.WriteJSON(w, http.StatusOK, dto.MapStatsResponse(resp))
	}
}
