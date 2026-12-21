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

func GetArtistHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetArtistHandler: Received request to retrieve artist")

		id, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistHandler: Invalid artist id")
			return err
		}

		l.Debug().Msgf("GetArtistHandler: Retrieving artist with ID %d", id)

		artist, err := svc.GetArtist(ctx, id)
		if err != nil {
			l.Err(err).Msgf("GetArtistHandler: Failed to retrieve artist with ID %d", id)
			if errors.Is(err, application.ErrNotFound) {
				return httperr.NotFound("artist with specified id could not be found")
			}
			return httperr.Internal("failed to retrieve artist")
		}

		l.Debug().Msgf("GetArtistHandler: Successfully retrieved artist with ID %d", id)
		httperr.WriteJSON(w, http.StatusOK, dto.MapArtist(artist))
		return nil
	})
}

// GetArtistAliasesHandler retrieves all aliases for a given artist.
func GetArtistAliasesHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistAliasesHandler: Invalid artist id")
			return err
		}

		aliases, err := svc.GetArtistAliases(ctx, artistID)
		if err != nil {
			l.Err(err).Msg("GetArtistAliasesHandler: Failed to get artist aliases")
			return httperr.Internal("failed to retrieve aliases")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapAliases(aliases))
		return nil
	})
}

// GetArtistInterestHandler retrieves interest data for a given artist.
func GetArtistInterestHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistInterestHandler: Invalid artist id")
			return err
		}

		buckets, err := parseBuckets(r)
		if err != nil {
			l.Debug().Msg("GetArtistInterestHandler: Invalid buckets parameter")
			return err
		}

		interest, err := svc.GetArtistInterest(ctx, artistID, buckets)
		if err != nil {
			l.Err(err).Msg("GetArtistInterestHandler: Failed to query interest")
			return httperr.Internal("failed to retrieve interest")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapInterestBuckets(interest))
		return nil
	})
}
