package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type SearchResults = dto.SearchResponse

func SearchHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		q := r.URL.Query().Get("q")

		l.Debug().Msgf("SearchHandler: Received search with query: %s", r.URL.Query().Encode())

		results, err := svc.Search(ctx, q)
		if err != nil {
			l.Err(err).Msg("Failed to search in database")
			return httperr.Internal("failed to search in database")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapSearchResponse(results))
		return nil
	})
}
