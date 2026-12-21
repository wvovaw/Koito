package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

func LoginHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LoginHandler: Received request")

		body, err := utils.DecodeBody[struct {
			Username   string `json:"username"`
			Password   string `json:"password"`
			RememberMe bool   `json:"remember_me"`
		}](r)
		if err != nil || body.Username == "" || body.Password == "" {
			l.Debug().Msg("LoginHandler: Missing or invalid credentials")
			utils.WriteError(w, "username and password required", http.StatusBadRequest)
			return
		}

		result, err := auth.Login(ctx, body.Username, body.Password, body.RememberMe)
		if err != nil {
			if errors.Is(err, application.ErrInvalidCredentials) {
				l.Debug().Msg("LoginHandler: Invalid credentials")
				utils.WriteError(w, "invalid credentials", http.StatusUnauthorized)
				return
			}
			l.Error().Err(err).Msg("LoginHandler: Authentication failed")
			utils.WriteError(w, "authentication failed", http.StatusInternalServerError)
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "koito_session",
			Value:    result.Session.ID.String(),
			Expires:  result.ExpiresAt,
			Path:     "/",
			HttpOnly: true,
			Secure:   cookieSecure(r),
			SameSite: http.SameSiteLaxMode,
		})

		l.Debug().Msgf("LoginHandler: User %d authenticated", result.User.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func LogoutHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LogoutHandler: Received request")

		if !sameOrigin(r) {
			l.Debug().Msg("LogoutHandler: Rejected cross-origin request")
			utils.WriteError(w, "cross-origin request forbidden", http.StatusForbidden)
			return
		}

		cookie, err := r.Cookie("koito_session")
		if err == nil {
			sid, err := uuid.Parse(cookie.Value)
			if err != nil {
				l.Debug().AnErr("error", err).Msg("LogoutHandler: Invalid session ID")
			} else if err := auth.Logout(ctx, sid); err != nil {
				l.Error().Err(err).Msg("LogoutHandler: Failed to delete session")
			}
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "koito_session",
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Secure:   cookieSecure(r),
			MaxAge:   -1,
			SameSite: http.SameSiteLaxMode,
		})

		l.Debug().Msg("LogoutHandler: Session terminated")
		w.WriteHeader(http.StatusNoContent)
	}
}

func cookieSecure(r *http.Request) bool {
	switch cfg.CookieSecureMode() {
	case cfg.SecureCookieAlways:
		return true
	case cfg.SecureCookieNever:
		return false
	}
	if r.TLS != nil {
		return true
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if i := strings.IndexByte(proto, ','); i >= 0 {
		proto = proto[:i]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// sameOrigin rejects cross-origin browser requests using Origin, or Referer
// when Origin is absent. Requests with neither header are allowed (non-browser
// clients); SameSite=Lax covers browser CSRF when headers are stripped.
func sameOrigin(r *http.Request) bool {
	raw := r.Header.Get("Origin")
	if raw == "" {
		raw = r.Header.Get("Referer")
	}
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func MeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("MeHandler: Received request")

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("MeHandler: Unauthorized access")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		l.Debug().Msgf("MeHandler: Returning user data for ID %d", user.ID)
		utils.WriteJSON(w, http.StatusOK, dto.MapUser(user))
	}
}

func UpdateUserHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("UpdateUserHandler: Received request")

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("UpdateUserHandler: Unauthorized access")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		body, err := utils.DecodeBody[struct {
			Username *string `json:"username"`
			Password *string `json:"password"`
		}](r)
		if err != nil {
			l.Debug().Msg("UpdateUserHandler: Invalid request body")
			utils.WriteError(w, "invalid request", http.StatusBadRequest)
			return
		}

		if body.Username == nil && body.Password == nil {
			l.Debug().Msg("UpdateUserHandler: No update parameters provided")
			utils.WriteError(w, "no changes specified", http.StatusBadRequest)
			return
		}

		if err := auth.UpdateUser(ctx, user.ID, body.Username, body.Password); err != nil {
			l.Error().Err(err).Msg("UpdateUserHandler: Update failed")
			switch {
			case errors.Is(err, application.ErrInvalidInput):
				utils.WriteError(w, "invalid username or password", http.StatusBadRequest)
			case errors.Is(err, application.ErrConflict):
				utils.WriteError(w, "username already taken", http.StatusConflict)
			default:
				utils.WriteError(w, "update failed", http.StatusInternalServerError)
			}
			return
		}

		l.Debug().Msgf("UpdateUserHandler: User %d updated", user.ID)
		w.WriteHeader(http.StatusNoContent)
	}
}
