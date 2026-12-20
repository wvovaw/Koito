package handlers

import (
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

type LbzValidateResponse struct {
	Code     int    `json:"code"`
	Message  string `json:"message,omitempty"`
	Valid    bool   `json:"valid,omitempty"`
	UserName string `json:"user_name,omitempty"`
}

func LbzValidateTokenHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LbzValidateTokenHandler: Validating user token")

		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("LbzValidateTokenHandler: Invalid token, user not found in context")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		l.Debug().Msgf("LbzValidateTokenHandler: Token valid for user '%s'", u.Username)
		utils.WriteJSON(w, http.StatusOK, LbzValidateResponse{
			Code:     http.StatusOK,
			Message:  "Token valid.",
			Valid:    true,
			UserName: u.Username,
		})
	}
}
