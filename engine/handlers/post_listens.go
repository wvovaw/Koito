package handlers

import (
	"net/http"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func SubmitListenWithIDHandler(svc *application.CatalogService) http.HandlerFunc {
	var defaultClientStr = "Koito Web UI"
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		l.Debug().Msg("SubmitListenWithIDHandler: Got request")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("SubmitListenWithIDHandler: Unauthorized request (user context is nil)")
			return httperr.Unauthorized()
		}

		body, err := decodeBody[struct {
			TrackID int32  `json:"track_id"`
			Unix    int64  `json:"unix"`
			Client  string `json:"client"`
		}](r, "track_id and unix (timestamp) must be provided")
		if err != nil || body.TrackID == 0 || body.Unix == 0 {
			l.Debug().Msg("SubmitListenWithIDHandler: Invalid or missing required fields in request body")
			return httperr.BadRequest("track_id and unix (timestamp) must be provided")
		}

		if time.Now().Unix() < body.Unix {
			l.Debug().Msg("SubmitListenWithIDHandler: Timestamp is in the future")
			return httperr.BadRequest("invalid timestamp")
		}

		client := body.Client
		if client == "" {
			client = defaultClientStr
		}

		if err = svc.SaveListen(ctx, body.TrackID, time.Unix(body.Unix, 0), u.ID, client); err != nil {
			l.Err(err).Msg("SubmitListenWithIDHandler: Failed to submit listen")
			return httperr.Internal("failed to submit listen")
		}

		w.WriteHeader(http.StatusCreated)
		return nil
	})
}
