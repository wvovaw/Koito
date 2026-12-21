package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

func FirstActivityHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		first, err := svc.FirstActivity(ctx)
		if err != nil {
			l.Debug().Err(err).Msg("Failed to get first listen unix")
			utils.WriteError(w, "failed to get first listen activity", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, dto.MapFirstActivity(first))
	}
}
