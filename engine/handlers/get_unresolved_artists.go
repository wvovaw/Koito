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

func GetUnresolvedArtistsHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		opts, err := OptsFromRequest(r)
		if err != nil {
			return err
		}

		result, err := svc.GetUnresolvedArtists(ctx, opts, r.URL.Query().Get("q"), r.URL.Query().Get("reason"))
		if err != nil {
			if errors.Is(err, application.ErrInvalidResolutionReason) {
				return httperr.BadRequest("invalid reason")
			}
			l.Err(err).Msg("GetUnresolvedArtistsHandler: Failed to retrieve unresolved artists")
			return httperr.Internal("failed to get artists")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapPaginatedArtists(result))
		return nil
	})
}
