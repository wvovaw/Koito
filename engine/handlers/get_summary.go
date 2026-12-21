package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func SummaryHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		l.Debug().Msg("SummaryHandler: Received request to retrieve summary")
		timeframe, err := TimeframeFromRequest(r)
		if err != nil {
			return err
		}

		summary, err := svc.GenerateSummary(ctx, timeframe)
		if err != nil {
			l.Err(err).Any("timeframe", timeframe).Msg("SummaryHandler: Failed to generate summary")
			return httperr.Internal("failed to generate summary")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapSummary(summary))
		return nil
	})
}
