package handlers

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

type ArtistCountriesResponse = dto.ArtistCountriesResponse

func GetArtistCountryCountsHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetArtistCountryCountsHandler: Received request to retrieve artist country counts")

		tf, err := timeframeDefaultAllTime(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}

		resp, err := svc.GetArtistCountryCounts(ctx, tf)
		if err != nil {
			l.Err(err).Msg("GetArtistCountryCountsHandler: Failed to retrieve artist country counts")
			utils.WriteError(w, "failed to get artist countries", http.StatusBadRequest)
			return
		}

		utils.WriteJSON(w, http.StatusOK, dto.MapArtistCountriesResponse(resp))
	}
}

func GetArtistsByCountryHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		country := chi.URLParam(r, "country")
		l.Debug().Msgf("GetArtistsByCountryHandler: Received request for country %s", country)

		opts, err := optsDefaultAllTime(r)
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}

		result, err := svc.GetArtistsByCountry(ctx, country, opts, r.URL.Query().Get("q"))
		if err != nil {
			if errors.Is(err, application.ErrInvalidCountry) {
				utils.WriteError(w, "invalid country", http.StatusBadRequest)
				return
			}
			l.Err(err).Msg("GetArtistsByCountryHandler: Failed to retrieve artists by country")
			utils.WriteError(w, "failed to get artists", http.StatusBadRequest)
			return
		}

		utils.WriteJSON(w, http.StatusOK, dto.MapPaginatedArtists(result))
	}
}
