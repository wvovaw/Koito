package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/utils"
)

// DeleteListenHandler deletes a listen addressed by track id and listen timestamp.
// It is kept for backwards compatibility with older clients and providers;
// new callers should use DeleteListenByIDHandler instead.
func DeleteListenHandler(store db.ListenStore, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteListenHandler: Received request to delete listen record")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("DeleteListenHandler: Unauthorized request (user context is nil)")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		trackIDStr := r.URL.Query().Get("track_id")
		if trackIDStr == "" {
			l.Debug().Msg("DeleteListenHandler: Missing track ID in request")
			utils.WriteError(w, "track_id must be provided", http.StatusBadRequest)
			return
		}

		trackID, err := strconv.Atoi(trackIDStr)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenHandler: Invalid track ID")
			utils.WriteError(w, "invalid id", http.StatusBadRequest)
			return
		}

		unixStr := r.URL.Query().Get("unix")
		if unixStr == "" {
			l.Debug().Msg("DeleteListenHandler: Missing timestamp in request")
			utils.WriteError(w, "unix timestamp must be provided", http.StatusBadRequest)
			return
		}

		unix, err := strconv.ParseInt(unixStr, 10, 64)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenHandler: Invalid timestamp")
			utils.WriteError(w, "invalid unix timestamp", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("DeleteListenHandler: Deleting listen record for track ID %d at timestamp %d", trackID, unix)

		err = store.DeleteListen(ctx, u.ID, int32(trackID), time.Unix(unix, 0))
		if err != nil {
			l.Err(err).Msg("DeleteListenHandler: Failed to delete listen record")
			utils.WriteError(w, "failed to delete listen", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)
		l.Debug().Msgf("DeleteListenHandler: Successfully deleted listen record for track ID %d at timestamp %d", trackID, unix)
		w.WriteHeader(http.StatusNoContent)
	}
}

func DeleteListenByIDHandler(store db.ListenStore, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteListenByIDHandler: Received request to delete listen record")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("DeleteListenByIDHandler: Unauthorized request (user context is nil)")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		listenID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenByIDHandler: Invalid listen ID")
			utils.WriteError(w, "invalid id", http.StatusBadRequest)
			return
		}

		l.Debug().Msgf("DeleteListenByIDHandler: Deleting listen record with ID %d", listenID)

		if err := store.DeleteListenByID(ctx, u.ID, listenID); err != nil {
			l.Err(err).Msg("DeleteListenByIDHandler: Failed to delete listen record")
			utils.WriteError(w, "failed to delete listen", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)
		l.Debug().Msgf("DeleteListenByIDHandler: Successfully deleted listen record with ID %d", listenID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func PurgeAllDataHandler(store db.DB, cache *memkv.InMemoryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("PurgeAllDataHandler: Received request to purge all data")

		if err := store.PurgeAllData(ctx); err != nil {
			l.Err(err).Msg("PurgeAllDataHandler: Failed to purge all data")
			utils.WriteError(w, "failed to purge data", http.StatusInternalServerError)
			return
		}

		invalidateStatsCache(cache)
		l.Debug().Msg("PurgeAllDataHandler: Successfully purged all data")
		w.WriteHeader(http.StatusNoContent)
	}
}
