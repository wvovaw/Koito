package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

// DeleteListenHandler deletes a listen addressed by track id and listen timestamp.
// It is kept for backwards compatibility with older clients and providers;
// new callers should use DeleteListenByIDHandler instead.
func DeleteListenHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteListenHandler: Received request to delete listen record")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("DeleteListenHandler: Unauthorized request (user context is nil)")
			return httperr.Unauthorized()
		}

		trackIDStr := r.URL.Query().Get("track_id")
		if trackIDStr == "" {
			l.Debug().Msg("DeleteListenHandler: Missing track ID in request")
			return httperr.BadRequest("track_id must be provided")
		}

		trackID, err := strconv.Atoi(trackIDStr)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenHandler: Invalid track ID")
			return httperr.BadRequest("invalid id")
		}

		unixStr := r.URL.Query().Get("unix")
		if unixStr == "" {
			l.Debug().Msg("DeleteListenHandler: Missing timestamp in request")
			return httperr.BadRequest("unix timestamp must be provided")
		}

		unix, err := strconv.ParseInt(unixStr, 10, 64)
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenHandler: Invalid timestamp")
			return httperr.BadRequest("invalid unix timestamp")
		}

		l.Debug().Msgf("DeleteListenHandler: Deleting listen record for track ID %d at timestamp %d", trackID, unix)

		err = svc.DeleteListen(ctx, u.ID, int32(trackID), time.Unix(unix, 0))
		if err != nil {
			l.Err(err).Msg("DeleteListenHandler: Failed to delete listen record")
			return mutationError(err, "listen not found", "listen conflict", "failed to delete listen")
		}

		l.Debug().Msgf("DeleteListenHandler: Successfully deleted listen record for track ID %d at timestamp %d", trackID, unix)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func DeleteListenByIDHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("DeleteListenByIDHandler: Received request to delete listen record")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("DeleteListenByIDHandler: Unauthorized request (user context is nil)")
			return httperr.Unauthorized()
		}

		listenID, err := parseIDParam(r, "id", "invalid id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteListenByIDHandler: Invalid listen ID")
			return err
		}

		l.Debug().Msgf("DeleteListenByIDHandler: Deleting listen record with ID %d", listenID)

		if err := svc.DeleteListenByID(ctx, u.ID, listenID); err != nil {
			l.Err(err).Msg("DeleteListenByIDHandler: Failed to delete listen record")
			return mutationError(err, "listen not found", "listen conflict", "failed to delete listen")
		}

		l.Debug().Msgf("DeleteListenByIDHandler: Successfully deleted listen record with ID %d", listenID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func PurgeAllDataHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("PurgeAllDataHandler: Received request to purge all data")

		if err := svc.PurgeAllData(ctx); err != nil {
			l.Err(err).Msg("PurgeAllDataHandler: Failed to purge all data")
			return httperr.Internal("failed to purge data")
		}

		l.Debug().Msg("PurgeAllDataHandler: Successfully purged all data")
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
