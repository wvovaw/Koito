package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

type ListenActivityResponse = dto.ListenActivityResponse

func GetListenActivityHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetListenActivityHandler: Received request to retrieve listen activity")

		opts, err := listenActivityOptsFromRequest(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("GetListenActivityHandler: Retrieving listen activity with options: %+v", opts)

		resp, err := svc.GetListenActivity(ctx, opts)
		if err != nil {
			if errors.Is(err, application.ErrListenStreak) {
				l.Err(err).Msg("GetListenActivityHandler: Failed to retrieve listen streak")
				utils.WriteError(w, "failed to retrieve listen streak", http.StatusInternalServerError)
				return
			}
			l.Err(err).Msg("GetListenActivityHandler: Failed to retrieve listen activity")
			utils.WriteError(w, "failed to retrieve listen activity", http.StatusInternalServerError)
			return
		}

		l.Debug().Msg("GetListenActivityHandler: Successfully retrieved listen activity")
		utils.WriteJSON(w, http.StatusOK, dto.MapListenActivityResponse(resp))
	}
}
