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

func GetTrackHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetTrackHandler: Received request to retrieve track")

		id, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetTrackHandler: Invalid track id")
			return err
		}

		l.Debug().Msgf("GetTrackHandler: Retrieving track with ID %d", id)

		track, err := svc.GetTrack(ctx, id)
		if err != nil {
			l.Err(err).Msgf("GetTrackHandler: Failed to retrieve track with ID %d", id)
			if errors.Is(err, application.ErrNotFound) {
				return httperr.NotFound("track with specified id could not be found")
			}
			return httperr.Internal("failed to retrieve track")
		}

		l.Debug().Msgf("GetTrackHandler: Successfully retrieved track with ID %d", id)
		httperr.WriteJSON(w, http.StatusOK, dto.MapTrack(track))
		return nil
	})
}

// GetTrackAliasesHandler retrieves all aliases for a given track.
func GetTrackAliasesHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetTrackAliasesHandler: Invalid track id")
			return err
		}

		aliases, err := svc.GetTrackAliases(ctx, trackID)
		if err != nil {
			l.Err(err).Msg("GetTrackAliasesHandler: Failed to get track aliases")
			return httperr.Internal("failed to retrieve aliases")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapAliases(aliases))
		return nil
	})
}

// GetArtistsForTrackHandler retrieves all artists for a given track.
func GetArtistsForTrackHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistsForTrackHandler: Invalid track id")
			return err
		}

		artists, err := svc.GetArtistsForTrack(ctx, trackID)
		if err != nil {
			l.Err(err).Msg("GetArtistsForTrackHandler: Failed to retrieve artists")
			return httperr.Internal("failed to retrieve artists")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapArtists(artists))
		return nil
	})
}

// GetTrackInterestHandler retrieves interest data for a given track.
func GetTrackInterestHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetTrackInterestHandler: Invalid track id")
			return err
		}

		buckets, err := parseBuckets(r)
		if err != nil {
			l.Debug().Msg("GetTrackInterestHandler: Invalid buckets parameter")
			return err
		}

		interest, err := svc.GetTrackInterest(ctx, trackID, buckets)
		if err != nil {
			l.Err(err).Msg("GetTrackInterestHandler: Failed to query interest")
			return httperr.Internal("failed to retrieve interest")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapInterestBuckets(interest))
		return nil
	})
}
