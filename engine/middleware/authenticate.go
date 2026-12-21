package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type MiddlwareContextKey string

const (
	UserContextKey   MiddlwareContextKey = "user"
	apikeyContextKey MiddlwareContextKey = "apikeyID"
)

type AuthMode int

const (
	AuthModeSessionCookie AuthMode = iota
	AuthModeAPIKey
	AuthModeSessionOrAPIKey
	AuthModeLoginGate
)

// Authenticator is the application auth service surface used by middleware.
type Authenticator interface {
	AuthenticateSession(ctx context.Context, cookieValue string) (*models.User, error)
	AuthenticateAPIKey(ctx context.Context, authorizationHeader string) (*models.User, error)
}

// Authenticate enforces the given authentication mode. loginGate is evaluated
// per request for AuthModeLoginGate so configuration can change at runtime.
func Authenticate(auth Authenticator, mode AuthMode, loginGate func() bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			l := logger.FromContext(ctx)

			var user *models.User
			var err error

			switch mode {
			case AuthModeSessionCookie:
				user, err = validateSession(ctx, auth, r)

			case AuthModeAPIKey:
				user, err = validateAPIKey(ctx, auth, r)

			case AuthModeSessionOrAPIKey:
				user, err = validateSession(ctx, auth, r)
				if err != nil || user == nil {
					user, err = validateAPIKey(ctx, auth, r)
				}

			case AuthModeLoginGate:
				if loginGate != nil && loginGate() {
					user, err = validateSession(ctx, auth, r)
					if err != nil || user == nil {
						user, err = validateAPIKey(ctx, auth, r)
					}
				} else {
					next.ServeHTTP(w, r)
					return
				}
			}

			if err != nil {
				l.Err(err).Msg("authentication failed")
				httperr.Write(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			if user == nil {
				httperr.Write(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			ctx = context.WithValue(ctx, UserContextKey, user)
			r = r.WithContext(ctx)

			next.ServeHTTP(w, r)
		})
	}
}

func validateSession(ctx context.Context, auth Authenticator, r *http.Request) (*models.User, error) {
	l := logger.FromContext(r.Context())
	l.Debug().Msg("ValidateSession: Checking user authentication via session cookie")

	cookie, err := r.Cookie("koito_session")
	if err != nil {
		l.Debug().Msg("ValidateSession: No session cookie found")
		return nil, errors.New("session cookie is missing")
	}
	return auth.AuthenticateSession(ctx, cookie.Value)
}

func validateAPIKey(ctx context.Context, auth Authenticator, r *http.Request) (*models.User, error) {
	l := logger.FromContext(ctx)
	l.Debug().Msg("ValidateApiKey: Checking if user is already authenticated")

	authH := r.Header.Get("Authorization")
	if authH == "" {
		return nil, nil // no header present, not an error
	}
	return auth.AuthenticateAPIKey(ctx, authH)
}

func GetUserFromContext(ctx context.Context) *models.User {
	user, ok := ctx.Value(UserContextKey).(*models.User)
	if !ok {
		return nil
	}
	return user
}
