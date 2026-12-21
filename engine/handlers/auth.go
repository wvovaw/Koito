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
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func LoginHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LoginHandler: Received request")

		body, err := decodeBody[struct {
			Username   string `json:"username"`
			Password   string `json:"password"`
			RememberMe bool   `json:"remember_me"`
		}](r, "username and password required")
		if err != nil || body.Username == "" || body.Password == "" {
			l.Debug().Msg("LoginHandler: Missing or invalid credentials")
			return httperr.BadRequest("username and password required")
		}

		result, err := auth.Login(ctx, body.Username, body.Password, body.RememberMe)
		if err != nil {
			if errors.Is(err, application.ErrInvalidCredentials) {
				l.Debug().Msg("LoginHandler: Invalid credentials")
				return httperr.Unauthorized()
			}
			l.Error().Err(err).Msg("LoginHandler: Authentication failed")
			return httperr.Internal("authentication failed")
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
		return nil
	})
}

func LogoutHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("LogoutHandler: Received request")

		if !sameOrigin(r) {
			l.Debug().Msg("LogoutHandler: Rejected cross-origin request")
			return httperr.Forbidden("cross-origin request forbidden")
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
		return nil
	})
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
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("MeHandler: Received request")

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("MeHandler: Unauthorized access")
			return httperr.Unauthorized()
		}

		l.Debug().Msgf("MeHandler: Returning user data for ID %d", user.ID)
		httperr.WriteJSON(w, http.StatusOK, dto.MapUser(user))
		return nil
	})
}

func UpdateUserHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("UpdateUserHandler: Received request")

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("UpdateUserHandler: Unauthorized access")
			return httperr.Unauthorized()
		}

		body, err := decodeBody[struct {
			Username *string `json:"username"`
			Password *string `json:"password"`
		}](r, "invalid request")
		if err != nil {
			l.Debug().Msg("UpdateUserHandler: Invalid request body")
			return err
		}

		if body.Username == nil && body.Password == nil {
			l.Debug().Msg("UpdateUserHandler: No update parameters provided")
			return httperr.BadRequest("no changes specified")
		}

		if err := auth.UpdateUser(ctx, user.ID, body.Username, body.Password); err != nil {
			l.Error().Err(err).Msg("UpdateUserHandler: Update failed")
			switch {
			case errors.Is(err, application.ErrInvalidInput):
				return httperr.BadRequest("invalid username or password")
			case errors.Is(err, application.ErrConflict):
				return httperr.Conflict("username already taken")
			default:
				return httperr.Internal("update failed")
			}
		}

		l.Debug().Msgf("UpdateUserHandler: User %d updated", user.ID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
