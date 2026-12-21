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

func GetAlbumHandler(svc *application.AnalyticsService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetAlbumHandler: Received request to retrieve album")

		id, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumHandler: Invalid album id")
			return err
		}

		l.Debug().Msgf("GetAlbumHandler: Retrieving album with ID %d", id)

		album, err := svc.GetAlbum(ctx, id)
		if err != nil {
			l.Err(err).Msgf("GetAlbumHandler: Failed to retrieve album with ID %d", id)
			if errors.Is(err, application.ErrNotFound) {
				return httperr.NotFound("album with specified id could not be found")
			}
			return httperr.Internal("failed to retrieve album")
		}

		l.Debug().Msgf("GetAlbumHandler: Successfully retrieved album with ID %d", id)
		httperr.WriteJSON(w, http.StatusOK, dto.MapAlbum(album))
		return nil
	})
}

// GetAlbumAliasesHandler retrieves all aliases for a given album.
func GetAlbumAliasesHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumAliasesHandler: Invalid album id")
			return err
		}

		aliases, err := svc.GetAlbumAliases(ctx, albumID)
		if err != nil {
			l.Err(err).Msg("GetAlbumAliasesHandler: Failed to get album aliases")
			return httperr.Internal("failed to retrieve aliases")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapAliases(aliases))
		return nil
	})
}

// GetArtistsForAlbumHandler retrieves all artists for a given album.
func GetArtistsForAlbumHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetArtistsForAlbumHandler: Invalid album id")
			return err
		}

		artists, err := svc.GetArtistsForAlbum(ctx, albumID)
		if err != nil {
			l.Err(err).Msg("GetArtistsForAlbumHandler: Failed to retrieve artists")
			return httperr.Internal("failed to retrieve artists")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapArtists(artists))
		return nil
	})
}

// GetAlbumInterestHandler retrieves interest data for a given album.
func GetAlbumInterestHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("GetAlbumInterestHandler: Invalid album id")
			return err
		}

		buckets, err := parseBuckets(r)
		if err != nil {
			l.Debug().Msg("GetAlbumInterestHandler: Invalid buckets parameter")
			return err
		}

		interest, err := svc.GetAlbumInterest(ctx, albumID, buckets)
		if err != nil {
			l.Err(err).Msg("GetAlbumInterestHandler: Failed to query interest")
			return httperr.Internal("failed to retrieve interest")
		}

		httperr.WriteJSON(w, http.StatusOK, dto.MapInterestBuckets(interest))
		return nil
	})
}
