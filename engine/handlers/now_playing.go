package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type NowPlayingResponse = dto.NowPlaying

func NowPlayingHandler(svc *application.AnalyticsService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("NowPlayingHandler: Got request")

		track, err := svc.NowPlaying(ctx)
		if err != nil {
			if errors.Is(err, application.ErrInvalidNowPlayingCache) {
				l.Debug().Msg("NowPlayingHandler: Failed type assertion for trackIdI")
				return httperr.Internal("internal server error")
			}
			l.Error().Err(err).Msg("NowPlayingHandler: Failed to get track from database")
			return httperr.Internal("failed to fetch currently playing track from database")
		}
		httperr.WriteJSON(w, http.StatusOK, dto.MapNowPlaying(track))
		return nil
	})
}
