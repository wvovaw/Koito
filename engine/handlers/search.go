package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

type SearchResults = dto.SearchResponse

func SearchHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		q := r.URL.Query().Get("q")

		l.Debug().Msgf("SearchHandler: Received search with query: %s", r.URL.Query().Encode())

		results, err := svc.Search(ctx, q)
		if err != nil {
			l.Err(err).Msg("Failed to search in database")
			utils.WriteError(w, "failed to search in database", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusOK, dto.MapSearchResponse(results))
	}
}
