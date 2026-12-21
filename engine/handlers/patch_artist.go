package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func SetPrimaryArtistAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryArtistAliasHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Alias string `json:"alias"`
		}](r)
		if err != nil || body.Alias == "" {
			l.Debug().Msg("SetPrimaryArtistAliasHandler: Invalid or missing alias in request body")
			utils.WriteError(w, "alias must be provided", http.StatusBadRequest)
			return
		}

		if err = svc.SetPrimaryArtistAlias(ctx, artistID, body.Alias); err != nil {
			l.Error().Err(err).Msg("SetPrimaryArtistAliasHandler: Failed to set artist primary alias")
			writeMutationError(w, err, "alias not found", "alias conflict", "failed to set primary alias")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

// UpdateArtistHandler updates a given artist.
func UpdateArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateArtistHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			MBID *string `json:"mbid"`
		}](r)
		if err != nil {
			l.Debug().Msg("UpdateArtistHandler: Invalid request body")
			utils.WriteError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		if body.MBID == nil {
			l.Debug().Msg("UpdateArtistHandler: Request body contains no updatable fields")
			utils.WriteError(w, "no updatable fields provided", http.StatusBadRequest)
			return
		}

		mbid, err := uuid.Parse(*body.MBID)
		if err != nil {
			l.Debug().Msg("UpdateArtistHandler: Provided MusicBrainz ID is invalid")
			utils.WriteError(w, "provided musicbrainz id is invalid", http.StatusBadRequest)
			return
		}

		if err = svc.UpdateArtist(ctx, artistID, mbid); err != nil {
			l.Error().Err(err).Msg("UpdateArtistHandler: Failed to update artist")
			writeMutationError(w, err, "artist not found", "musicbrainz id already in use", "failed to update artist")
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
