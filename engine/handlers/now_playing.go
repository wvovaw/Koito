package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

type NowPlayingResponse struct {
	CurrentlyPlaying bool          `json:"currently_playing"`
	Track            *models.Track `json:"track,omitempty"`
}

func NowPlayingHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("NowPlayingHandler: Got request")

		track, err := svc.NowPlaying(ctx)
		if err != nil {
			if errors.Is(err, application.ErrInvalidNowPlayingCache) {
				l.Debug().Msg("NowPlayingHandler: Failed type assertion for trackIdI")
				utils.WriteError(w, "internal server error", http.StatusInternalServerError)
				return
			}
			l.Error().Err(err).Msg("NowPlayingHandler: Failed to get track from database")
			utils.WriteError(w, "failed to fetch currently playing track from database", http.StatusInternalServerError)
			return
		}
		if track == nil {
			utils.WriteJSON(w, http.StatusOK, NowPlayingResponse{CurrentlyPlaying: false})
			return
		}
		utils.WriteJSON(w, http.StatusOK, NowPlayingResponse{CurrentlyPlaying: true, Track: track})
	}
}
