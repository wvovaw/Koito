package handlers

import (
	"fmt"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/utils"
)

func MergeArtistsHandler(store db.ArtistStore, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeArtistsHandler: Received request to merge artists")

		body, err := utils.DecodeBody[struct {
			MergeFromID  int32 `json:"merge_from_id"`
			ReplaceImage bool  `json:"replace_image"`
		}](r)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeArtistsHandler: request body invalid or missing")
			utils.WriteError(w, "request body is invalid or missing", http.StatusBadRequest)
			return
		} else if body.MergeFromID == 0 {
			l.Debug().AnErr("error", err).Msg("MergeArtistsHandler: required body key 'merge_from_id' invalid or missing")
			utils.WriteError(w, "merge_from_id is invalid or missing", http.StatusBadRequest)
			return
		}

		toId, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeArtistsHandler: Invalid artist id")
			utils.WriteError(w, "invalid artist id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("MergeArtistsHandler: Merging artists from ID %d to ID %d", body.MergeFromID, toId)

		err = store.MergeArtists(r.Context(), body.MergeFromID, toId, body.ReplaceImage)
		if err != nil {
			l.Err(err).Msg("MergeArtistsHandler: Failed to merge artists")
			utils.WriteError(w, "failed to merge artists", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)
		l.Debug().Msgf("MergeArtistsHandler: Successfully merged artists from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
	}
}

func MergeAlbumsHandler(store db.AlbumStore, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeAlbumsHandler: Received request to merge release groups")

		body, err := utils.DecodeBody[struct {
			MergeFromID  int32 `json:"merge_from_id"`
			ReplaceImage bool  `json:"replace_image"`
		}](r)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeAlbumsHandler: request body invalid or missing")
			utils.WriteError(w, "request body is invalid or missing", http.StatusBadRequest)
			return
		} else if body.MergeFromID == 0 {
			l.Debug().AnErr("error", err).Msg("MergeAlbumsHandler: required body key 'merge_from_id' invalid or missing")
			utils.WriteError(w, "merge_from_id is invalid or missing", http.StatusBadRequest)
			return
		}

		toId, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeAlbumsHandler: Invalid album id")
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("MergeAlbumsHandler: Merging albums from ID %d to ID %d", body.MergeFromID, toId)

		err = store.MergeAlbums(r.Context(), body.MergeFromID, toId, body.ReplaceImage)
		if err != nil {
			l.Err(err).Msg("MergeAlbumsHandler: Failed to merge albums")
			utils.WriteError(w, "failed to merge albums", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)
		l.Debug().Msgf("MergeAlbumsHandler: Successfully merged albums from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
	}
}

// MergeTracksResponse is returned by MergeTracksHandler when a merge could not
// move every listen. Conflicting listens stay on the source track instead of
// being deleted.
type MergeTracksResponse struct {
	ConflictingListens int64  `json:"conflicting_listens"`
	Message            string `json:"message"`
}

func MergeTracksHandler(store db.TrackStore, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("MergeTracksHandler: Received request to merge tracks")

		body, err := utils.DecodeBody[struct {
			MergeFromID    int32 `json:"merge_from_id"`
			CreateRedirect bool  `json:"create_redirect"`
		}](r)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeTracksHandler: request body invalid or missing")
			utils.WriteError(w, "request body is invalid or missing", http.StatusBadRequest)
			return
		} else if body.MergeFromID == 0 {
			l.Debug().AnErr("error", err).Msg("MergeTracksHandler: required body key 'merge_from_id' invalid or missing")
			utils.WriteError(w, "merge_from_id is invalid or missing", http.StatusBadRequest)
			return
		}

		toId, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("MergeTracksHandler: Invalid track id")
			utils.WriteError(w, "invalid track id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("MergeTracksHandler: Merging tracks from ID %d to ID %d", body.MergeFromID, toId)

		conflicts, err := store.MergeTracks(r.Context(), body.MergeFromID, toId, body.CreateRedirect)
		if err != nil {
			l.Err(err).Msg("MergeTracksHandler: Failed to merge tracks")
			utils.WriteError(w, "failed to merge tracks", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)

		if conflicts > 0 {
			l.Warn().Msgf(
				"MergeTracksHandler: %d listen(s) could not be moved from track %d to %d because of duplicate (track_id, listened_at); they remain on the source track",
				conflicts, body.MergeFromID, toId,
			)
			utils.WriteJSON(w, http.StatusOK, MergeTracksResponse{
				ConflictingListens: conflicts,
				Message: fmt.Sprintf(
					"%d listen(s) could not be moved because the target track already has a listen at the same timestamp. They were kept on the source track.",
					conflicts,
				),
			})
			return
		}

		l.Debug().Msgf("MergeTracksHandler: Successfully merged tracks from ID %d to ID %d", body.MergeFromID, toId)
		w.WriteHeader(http.StatusNoContent)
	}
}
