package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// SetPrimaryAlbumAliasHandler sets the primary alias for a given album.
func SetPrimaryAlbumAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumAliasHandler: Invalid album id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("SetPrimaryAlbumAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.SetPrimaryAlbumAlias(ctx, albumID, body.Alias); err != nil {
			l.Error().Err(err).Msg("SetPrimaryAlbumAliasHandler: Failed to set album primary alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to set primary alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// SetPrimaryAlbumArtistHandler sets whether a given artist is the primary artist for an album.
func SetPrimaryAlbumArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumArtistHandler: Invalid album id")
			return err
		}

		artistID, err := parseIDParam(r, "artist_id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumArtistHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			IsPrimary *bool `json:"is_primary"`
		}](r, "is_primary must be provided")
		if err != nil || body.IsPrimary == nil {
			l.Debug().Msg("SetPrimaryAlbumArtistHandler: Invalid or missing is_primary in request body")
			return httperr.BadRequest("is_primary must be provided")
		}

		if err = svc.SetPrimaryAlbumArtist(ctx, albumID, artistID, *body.IsPrimary); err != nil {
			l.Error().Err(err).Msg("SetPrimaryAlbumArtistHandler: Failed to set primary album artist")
			return mutationError(err, "album artist not found", "album artist conflict", "failed to set primary album artist")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// UpdateAlbumHandler updates a given album.
func UpdateAlbumHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateAlbumHandler: Invalid album id")
			return err
		}

		body, err := decodeBody[struct {
			MBID             *string `json:"mbid"`
			IsVariousArtists *bool   `json:"is_various_artists"`
		}](r, "invalid request body")
		if err != nil {
			l.Debug().Msg("UpdateAlbumHandler: Invalid request body")
			return err
		}

		if body.MBID == nil && body.IsVariousArtists == nil {
			l.Debug().Msg("UpdateAlbumHandler: Request body contains no updatable fields")
			return httperr.BadRequest("no updatable fields provided")
		}

		var mbid uuid.UUID
		if body.MBID != nil {
			mbid, err = uuid.Parse(*body.MBID)
			if err != nil {
				l.Debug().Msg("UpdateAlbumHandler: Provided MusicBrainz ID is invalid")
				return httperr.BadRequest("provided musicbrainz id is invalid")
			}
		}

		if err = svc.UpdateAlbum(ctx, albumID, mbid, body.IsVariousArtists); err != nil {
			l.Error().Err(err).Msg("UpdateAlbumHandler: Failed to update album")
			return mutationError(err, "album not found", "musicbrainz id already in use", "failed to update album")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
