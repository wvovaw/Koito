package handlers

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func MergeArtistsHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeArtistsHandler: Received request to merge artists")

		body, err := decodeBody[struct {
			MergeFromID  int32 `json:"merge_from_id"`
			ReplaceImage bool  `json:"replace_image"`
			TransferMbid bool  `json:"transfer_mbid"`
		}](r, "request body is invalid or missing")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeArtistsHandler: request body invalid or missing")
			return err
		} else if body.MergeFromID == 0 {
			l.Debug().Msg("MergeArtistsHandler: required body key 'merge_from_id' invalid or missing")
			return httperr.BadRequest("merge_from_id is invalid or missing")
		}

		toId, err := parseIDParam(r, "id", "invalid artist id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeArtistsHandler: Invalid artist id")
			return err
		}

		if body.MergeFromID == toId {
			l.Debug().Msg("MergeArtistsHandler: Source and target artists must differ")
			return httperr.BadRequest("source and target artists must differ")
		}

		l.Debug().Msgf("MergeArtistsHandler: Merging artists from ID %d to ID %d", body.MergeFromID, toId)

		err = svc.MergeArtists(r.Context(), body.MergeFromID, toId, body.ReplaceImage, body.TransferMbid)
		if err != nil {
			l.Err(err).Msg("MergeArtistsHandler: Failed to merge artists")
			if errors.Is(err, application.ErrInvalidInput) {
				return httperr.BadRequest("source artist has no musicbrainz id to transfer")
			}
			return mutationError(err, "artist not found", "artist conflict", "failed to merge artists")
		}

		l.Debug().Msgf("MergeArtistsHandler: Successfully merged artists from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func MergeAlbumsHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeAlbumsHandler: Received request to merge release groups")

		body, err := decodeBody[struct {
			MergeFromID  int32 `json:"merge_from_id"`
			ReplaceImage bool  `json:"replace_image"`
		}](r, "request body is invalid or missing")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeAlbumsHandler: request body invalid or missing")
			return err
		} else if body.MergeFromID == 0 {
			l.Debug().Msg("MergeAlbumsHandler: required body key 'merge_from_id' invalid or missing")
			return httperr.BadRequest("merge_from_id is invalid or missing")
		}

		toId, err := parseIDParam(r, "id", "invalid album id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeAlbumsHandler: Invalid album id")
			return err
		}

		l.Debug().Msgf("MergeAlbumsHandler: Merging albums from ID %d to ID %d", body.MergeFromID, toId)

		err = svc.MergeAlbums(r.Context(), body.MergeFromID, toId, body.ReplaceImage)
		if err != nil {
			l.Err(err).Msg("MergeAlbumsHandler: Failed to merge albums")
			return mutationError(err, "album not found", "album conflict", "failed to merge albums")
		}

		l.Debug().Msgf("MergeAlbumsHandler: Successfully merged albums from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

type MergeTracksResponse struct {
	ConflictingListens int64  `json:"conflicting_listens"`
	Message            string `json:"message"`
}

func MergeTracksHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeTracksHandler: Received request to merge tracks")

		body, err := decodeBody[struct {
			MergeFromID    int32 `json:"merge_from_id"`
			CreateRedirect bool  `json:"create_redirect"`
		}](r, "request body is invalid or missing")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeTracksHandler: request body invalid or missing")
			return err
		} else if body.MergeFromID == 0 {
			l.Debug().Msg("MergeTracksHandler: required body key 'merge_from_id' invalid or missing")
			return httperr.BadRequest("merge_from_id is invalid or missing")
		}

		toId, err := parseIDParam(r, "id", "invalid track id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeTracksHandler: Invalid track id")
			return err
		}

		l.Debug().Msgf("MergeTracksHandler: Merging tracks from ID %d to ID %d", body.MergeFromID, toId)

		conflicts, err := svc.MergeTracks(r.Context(), body.MergeFromID, toId, body.CreateRedirect)
		if err != nil {
			l.Err(err).Msg("MergeTracksHandler: Failed to merge tracks")
			return mutationError(err, "track not found", "track conflict", "failed to merge tracks")
		}

		if conflicts > 0 {
			l.Warn().Msgf(
				"MergeTracksHandler: %d listen(s) could not be moved from track %d to %d because of duplicate (track_id, listened_at); they remain on the source track",
				conflicts, body.MergeFromID, toId,
			)
			httperr.WriteJSON(w, http.StatusOK, MergeTracksResponse{
				ConflictingListens: conflicts,
				Message: fmt.Sprintf(
					"%d listen(s) could not be moved because the target track already has a listen at the same timestamp. They were kept on the source track.",
					conflicts,
				),
			})
			return nil
		}

		l.Debug().Msgf("MergeTracksHandler: Successfully merged tracks from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
