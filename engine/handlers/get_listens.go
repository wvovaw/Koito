package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func GetListensHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetListensHandler: Received request to retrieve listens")

		opts, err := OptsFromRequest(r)
		if err != nil {
			return err
		}
		l.Debug().Msgf("GetListensHandler: Retrieving listens with options: %+v", opts)

		listens, err := svc.GetListens(ctx, opts)
		if err != nil {
			l.Err(err).Msg("GetListensHandler: Failed to retrieve listens")
			return httperr.Internal("failed to get listens")
		}

		l.Debug().Msg("GetListensHandler: Successfully retrieved listens")
		httperr.WriteJSON(w, http.StatusOK, dto.MapPaginatedListens(listens))
		return nil
	})
}
