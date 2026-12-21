package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type LbzValidateResponse struct {
	Code     int    `json:"code"`
	Message  string `json:"message,omitempty"`
	Valid    bool   `json:"valid,omitempty"`
	UserName string `json:"user_name,omitempty"`
}

func LbzValidateTokenHandler() http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LbzValidateTokenHandler: Validating user token")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("LbzValidateTokenHandler: Invalid token, user not found in context")
			return httperr.Unauthorized()
		}

		l.Debug().Msgf("LbzValidateTokenHandler: Token valid for user '%s'", u.Username)
		httperr.WriteJSON(w, http.StatusOK, LbzValidateResponse{
			Code:     http.StatusOK,
			Message:  "Token valid.",
			Valid:    true,
			UserName: u.Username,
		})
		return nil
	})
}
