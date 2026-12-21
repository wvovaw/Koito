package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

// SetPrimaryAlbumAliasHandler sets the primary alias for a given album.
func SetPrimaryAlbumAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumAliasHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Alias string `json:"alias"`
		}](r)
		if err != nil || body.Alias == "" {
			l.Debug().Msg("SetPrimaryAlbumAliasHandler: Invalid or missing alias in request body")
			utils.WriteError(w, "alias must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.SetPrimaryAlbumAlias(ctx, albumID, body.Alias); err != nil {
			l.Error().Err(err).Msg("SetPrimaryAlbumAliasHandler: Failed to set album primary alias")
			writeMutationError(w, err, "alias not found", "alias conflict", "failed to set primary alias")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// SetPrimaryAlbumArtistHandler sets whether a given artist is the primary artist for an album.
func SetPrimaryAlbumArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumArtistHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		artistID, err := utils.ParseIDParam(r, "artist_id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryAlbumArtistHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			IsPrimary *bool `json:"is_primary"`
		}](r)
		if err != nil || body.IsPrimary == nil {
			l.Debug().Msg("SetPrimaryAlbumArtistHandler: Invalid or missing is_primary in request body")
			utils.WriteError(w, "is_primary must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.SetPrimaryAlbumArtist(ctx, albumID, artistID, *body.IsPrimary); err != nil {
			l.Error().Err(err).Msg("SetPrimaryAlbumArtistHandler: Failed to set primary album artist")
			writeMutationError(w, err, "album artist not found", "album artist conflict", "failed to set primary album artist")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// UpdateAlbumHandler updates a given album.
func UpdateAlbumHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		albumID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateAlbumHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			MBID             *string `json:"mbid"`
			IsVariousArtists *bool   `json:"is_various_artists"`
		}](r)
		if err != nil {
			l.Debug().Msg("UpdateAlbumHandler: Invalid request body")
			utils.WriteError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		if body.MBID == nil && body.IsVariousArtists == nil {
			l.Debug().Msg("UpdateAlbumHandler: Request body contains no updatable fields")
			utils.WriteError(w, "no updatable fields provided", http.StatusBadRequest)
			return
		}

		var mbid uuid.UUID
		if body.MBID != nil {
			mbid, err = uuid.Parse(*body.MBID)
			if err != nil {
				l.Debug().Msg("UpdateAlbumHandler: Provided MusicBrainz ID is invalid")
				utils.WriteError(w, "provided musicbrainz id is invalid", http.StatusBadRequest)
				return
			}
		}

		if err = svc.UpdateAlbum(ctx, albumID, mbid, body.IsVariousArtists); err != nil {
			l.Error().Err(err).Msg("UpdateAlbumHandler: Failed to update album")
			writeMutationError(w, err, "album not found", "musicbrainz id already in use", "failed to update album")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
