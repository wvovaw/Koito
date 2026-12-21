package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func GetTopAlbumsHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetTopAlbumsHandler: Received request to retrieve top albums")

		opts, err := OptsFromRequest(r)
		if err != nil {
			return err
		}
		l.Debug().Msgf("GetTopAlbumsHandler: Retrieving top albums with options: %+v", opts)

		albums, err := svc.GetTopAlbums(ctx, opts)
		if err != nil {
			l.Err(err).Msg("GetTopAlbumsHandler: Failed to retrieve top albums")
			return httperr.Internal("failed to get albums")
		}

		l.Debug().Msg("GetTopAlbumsHandler: Successfully retrieved top albums")
		httperr.WriteJSON(w, http.StatusOK, dto.MapPaginatedAlbums(albums))
		return nil
	})
}
