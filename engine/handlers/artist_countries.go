package handlers

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type ArtistCountriesResponse = dto.ArtistCountriesResponse

func GetArtistCountryCountsHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetArtistCountryCountsHandler: Received request to retrieve artist country counts")

		tf, err := timeframeDefaultAllTime(r)
		if err != nil {
			return err
		}

		resp, err := svc.GetArtistCountryCounts(ctx, tf)
		if err != nil {
			l.Err(err).Msg("GetArtistCountryCountsHandler: Failed to retrieve artist country counts")
			return httperr.Internal("failed to get artist countries")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapArtistCountriesResponse(resp))
		return nil
	})
}

func GetArtistsByCountryHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		country := chi.URLParam(r, "country")
		l.Debug().Msgf("GetArtistsByCountryHandler: Received request for country %s", country)

		opts, err := optsDefaultAllTime(r)
		if err != nil {
			return err
		}

		result, err := svc.GetArtistsByCountry(ctx, country, opts, r.URL.Query().Get("q"))
		if err != nil {
			if errors.Is(err, application.ErrInvalidCountry) {
				return httperr.BadRequest("invalid country")
			}
			l.Err(err).Msg("GetArtistsByCountryHandler: Failed to retrieve artists by country")
			return httperr.Internal("failed to get artists")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapPaginatedArtists(result))
		return nil
	})
}
