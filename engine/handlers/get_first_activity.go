package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func FirstActivityHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		first, err := svc.FirstActivity(ctx)
		if err != nil {
			l.Debug().Err(err).Msg("Failed to get first listen unix")
			return httperr.Internal("failed to get first listen activity")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapFirstActivity(first))
		return nil
	})
}
