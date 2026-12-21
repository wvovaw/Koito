package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

type NowPlayingResponse = dto.NowPlaying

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
		utils.WriteJSON(w, http.StatusOK, dto.MapNowPlaying(track))
	}
}
