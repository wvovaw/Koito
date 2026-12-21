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

type ListenActivityResponse = dto.ListenActivityResponse

func GetListenActivityHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetListenActivityHandler: Received request to retrieve listen activity")

		opts, err := listenActivityOptsFromRequest(r)
		if err != nil {
			return err
		}

		l.Debug().Msgf("GetListenActivityHandler: Retrieving listen activity with options: %+v", opts)

		resp, err := svc.GetListenActivity(ctx, opts)
		if err != nil {
			if errors.Is(err, application.ErrListenStreak) {
				l.Err(err).Msg("GetListenActivityHandler: Failed to retrieve listen streak")
				return httperr.Internal("failed to retrieve listen streak")
			}
			l.Err(err).Msg("GetListenActivityHandler: Failed to retrieve listen activity")
			return httperr.Internal("failed to retrieve listen activity")
		}

		l.Debug().Msg("GetListenActivityHandler: Successfully retrieved listen activity")
		httperr.WriteJSON(w, http.StatusOK, dto.MapListenActivityResponse(resp))
		return nil
	})
}
