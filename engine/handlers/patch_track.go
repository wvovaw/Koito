package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// SetPrimaryTrackAliasHandler sets the primary alias for a given track.
func SetPrimaryTrackAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryTrackAliasHandler: Invalid track id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("SetPrimaryTrackAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.SetPrimaryTrackAlias(ctx, trackID, body.Alias); err != nil {
			l.Error().Err(err).Msg("SetPrimaryTrackAliasHandler: Failed to set track primary alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to set primary alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// SetPrimaryTrackArtistHandler sets whether a given artist is the primary artist for a track.
func SetPrimaryTrackArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryTrackArtistHandler: Invalid track id")
			return err
		}

		artistID, err := parseIDParam(r, "artist_id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryTrackArtistHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			IsPrimary *bool `json:"is_primary"`
		}](r, "is_primary must be provided")
		if err != nil || body.IsPrimary == nil {
			l.Debug().Msg("SetPrimaryTrackArtistHandler: Invalid or missing is_primary in request body")
			return httperr.BadRequest("is_primary must be provided")
		}

		if err = svc.SetPrimaryTrackArtist(ctx, trackID, artistID, *body.IsPrimary); err != nil {
			l.Error().Err(err).Msg("SetPrimaryTrackArtistHandler: Failed to set primary track artist")
			return mutationError(err, "track artist not found", "track artist conflict", "failed to set primary track artist")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// UpdateTrackHandler updates a given track.
func UpdateTrackHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		trackID, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateTrackHandler: Invalid track id")
			return err
		}

		body, err := decodeBody[struct {
			MBID *string `json:"mbid"`
		}](r, "invalid request body")
		if err != nil {
			l.Debug().Msg("UpdateTrackHandler: Invalid request body")
			return err
		}

		if body.MBID == nil {
			l.Debug().Msg("UpdateTrackHandler: Request body contains no updatable fields")
			return httperr.BadRequest("no updatable fields provided")
		}

		mbid, err := uuid.Parse(*body.MBID)
		if err != nil {
			l.Debug().Msg("UpdateTrackHandler: Provided MusicBrainz ID is invalid")
			return httperr.BadRequest("provided musicbrainz id is invalid")
		}

		if err = svc.UpdateTrack(ctx, trackID, mbid); err != nil {
			l.Error().Err(err).Msg("UpdateTrackHandler: Failed to update track")
			return mutationError(err, "track not found", "musicbrainz id already in use", "failed to update track")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
