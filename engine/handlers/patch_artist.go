package handlers

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func SetPrimaryArtistAliasHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("SetPrimaryArtistAliasHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			Alias string `json:"alias"`
		}](r, "alias must be provided")
		if err != nil || body.Alias == "" {
			l.Debug().Msg("SetPrimaryArtistAliasHandler: Invalid or missing alias in request body")
			return httperr.BadRequest("alias must be provided")
		}

		if err = svc.SetPrimaryArtistAlias(ctx, artistID, body.Alias); err != nil {
			l.Error().Err(err).Msg("SetPrimaryArtistAliasHandler: Failed to set artist primary alias")
			return mutationError(err, "alias not found", "alias conflict", "failed to set primary alias")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func UpdateArtistHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		artistID, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateArtistHandler: Invalid artist id")
			return err
		}

		body, err := decodeBody[struct {
			MBID *string `json:"mbid"`
		}](r, "invalid request body")
		if err != nil {
			l.Debug().Msg("UpdateArtistHandler: Invalid request body")
			return err
		}

		if body.MBID == nil {
			l.Debug().Msg("UpdateArtistHandler: Request body contains no updatable fields")
			return httperr.BadRequest("no updatable fields provided")
		}

		mbid, err := uuid.Parse(*body.MBID)
		if err != nil {
			l.Debug().Msg("UpdateArtistHandler: Provided MusicBrainz ID is invalid")
			return httperr.BadRequest("provided musicbrainz id is invalid")
		}

		if err = svc.UpdateArtist(ctx, artistID, mbid); err != nil {
			l.Error().Err(err).Msg("UpdateArtistHandler: Failed to update artist")
			if errors.Is(err, application.ErrMusicBrainzArtistNotFound) {
				return httperr.BadRequest("musicbrainz artist not found")
			}
			var conflict *application.ArtistMbidConflictError
			if errors.As(err, &conflict) && conflict.Artist != nil {
				httperr.WriteJSON(w, http.StatusConflict, dto.ArtistMbidConflict{
					Error: "musicbrainz id already in use",
					ExistingArtist: dto.SimpleArtist{
						ID:   conflict.Artist.ID,
						Name: conflict.Artist.Name,
					},
				})
				return nil
			}
			return mutationError(err, "artist not found", "musicbrainz id already in use", "failed to update artist")
		}

		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
