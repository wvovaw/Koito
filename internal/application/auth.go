package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

const (
	apiKeyLength    = 48
	apiKeyAlphabet  = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-"
	sessionDuration = 24 * time.Hour
	persistentTTL   = 30 * 24 * time.Hour
)

var (
	// ErrInvalidCredentials marks a login rejection (unknown user or bad password).
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthorized marks missing, malformed, expired or unknown credentials.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalidInput mirrors the repository validation sentinel for transport callers.
	ErrInvalidInput = db.ErrInvalidInput
	// ErrConflict mirrors the repository conflict sentinel for transport callers.
	ErrConflict = db.ErrConflict
)

type AuthDeps struct {
	Repository ports.AuthRepository
	Clock      ports.Clock
	TxManager  ports.TxManager
}

type AuthService struct {
	Repository ports.AuthRepository
	Clock      ports.Clock
	TxManager  ports.TxManager
}

func NewAuthService(deps AuthDeps) *AuthService {
	clock := deps.Clock
	if clock == nil {
		clock = ports.SystemClock{}
	}
	return &AuthService{
		Repository: deps.Repository,
		Clock:      clock,
		TxManager:  deps.TxManager,
	}
}

// LoginResult carries everything the transport needs to set the session cookie.
type LoginResult struct {
	User      *models.User
	Session   *models.Session
	ExpiresAt time.Time
}

// HashAPIKey returns the lowercase hex SHA-256 digest stored for a raw API key.
func HashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func generateAPIKey() (string, error) {
	ret := make([]byte, apiKeyLength)
	alphabetLen := big.NewInt(int64(len(apiKeyAlphabet)))
	for i := range ret {
		num, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", fmt.Errorf("generate api key: %w", err)
		}
		ret[i] = apiKeyAlphabet[num.Int64()]
	}
	return string(ret), nil
}

func (s *AuthService) Login(ctx context.Context, username, password string, remember bool) (*LoginResult, error) {
	user, err := s.Repository.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("login: get user: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword(user.Password, []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	ttl := sessionDuration
	if remember {
		ttl = persistentTTL
	}
	expiresAt := s.Clock.Now().Add(ttl)
	session, err := s.Repository.SaveSession(ctx, user.ID, expiresAt, remember)
	if err != nil {
		return nil, fmt.Errorf("login: save session: %w", err)
	}
	if session == nil {
		return nil, errors.New("login: save session returned nil session")
	}
	return &LoginResult{User: user, Session: session, ExpiresAt: expiresAt}, nil
}

func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := s.Repository.DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("logout: delete session: %w", err)
	}
	return nil
}

// AuthenticateSession validates the raw koito_session cookie value.
func (s *AuthService) AuthenticateSession(ctx context.Context, cookieValue string) (*models.User, error) {
	sid, err := uuid.Parse(cookieValue)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid session cookie", ErrUnauthorized)
	}
	return s.ValidateSession(ctx, sid)
}

func (s *AuthService) ValidateSession(ctx context.Context, sessionID uuid.UUID) (*models.User, error) {
	user, err := s.Repository.GetUserBySession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("validate session: get user: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("%w: session not found", ErrUnauthorized)
	}

	// The repository only renews persistent sessions (WHERE persistent = 1);
	// non-persistent sessions keep their original 24h expiry. Renewal is
	// best-effort and never blocks an otherwise valid session.
	_ = s.Repository.RefreshSession(ctx, sessionID, s.Clock.Now().Add(persistentTTL))
	return user, nil
}

// AuthenticateAPIKey parses an "Authorization: Token <key>" header and validates it.
func (s *AuthService) AuthenticateAPIKey(ctx context.Context, authorizationHeader string) (*models.User, error) {
	if authorizationHeader == "" {
		return nil, fmt.Errorf("%w: missing authorization header", ErrUnauthorized)
	}
	if len(authorizationHeader) < 6 || !strings.EqualFold(authorizationHeader[:6], "token ") {
		return nil, fmt.Errorf("%w: authorization header must be formatted 'Token {token}'", ErrUnauthorized)
	}
	token := strings.TrimSpace(authorizationHeader[6:])
	if token == "" {
		return nil, fmt.Errorf("%w: empty api key", ErrUnauthorized)
	}
	return s.ValidateAPIKey(ctx, token)
}

// ValidateAPIKey hashes the raw key before looking it up in the repository.
func (s *AuthService) ValidateAPIKey(ctx context.Context, rawKey string) (*models.User, error) {
	if rawKey == "" {
		return nil, fmt.Errorf("%w: empty api key", ErrUnauthorized)
	}
	user, err := s.Repository.GetUserByApiKey(ctx, HashAPIKey(rawKey))
	if err != nil {
		return nil, fmt.Errorf("validate api key: %w", err)
	}
	if user == nil {
		return nil, fmt.Errorf("%w: api key not found", ErrUnauthorized)
	}
	return user, nil
}

func (s *AuthService) UpdateUser(ctx context.Context, userID int32, username, password *string) error {
	if username == nil && password == nil {
		return fmt.Errorf("%w: no changes specified", ErrInvalidInput)
	}
	opts := db.UpdateUserOpts{ID: userID}
	if username != nil {
		opts.Username = *username
	}
	if password != nil {
		opts.Password = *password
	}
	if err := s.Repository.UpdateUser(ctx, opts); err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	return nil
}

func (s *AuthService) ListAPIKeys(ctx context.Context, userID int32) ([]models.ApiKey, error) {
	keys, err := s.Repository.GetApiKeysByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list api keys: %w", err)
	}
	out := make([]models.ApiKey, len(keys))
	for i, key := range keys {
		// Never expose the stored hash even if a repository populates it.
		key.Key = ""
		out[i] = key
	}
	return out, nil
}

// CreateAPIKey generates a raw key, stores only its SHA-256 hash and returns
// the raw key once on the saved metadata value.
func (s *AuthService) CreateAPIKey(ctx context.Context, userID int32, label string) (*models.ApiKey, error) {
	if label == "" {
		return nil, fmt.Errorf("%w: label is required", ErrInvalidInput)
	}
	raw, err := generateAPIKey()
	if err != nil {
		return nil, err
	}
	saved, err := s.Repository.SaveApiKey(ctx, db.SaveApiKeyOpts{
		Key:    HashAPIKey(raw),
		UserID: userID,
		Label:  label,
	})
	if err != nil {
		return nil, fmt.Errorf("create api key: save: %w", err)
	}
	if saved == nil {
		saved = &models.ApiKey{UserID: userID, Label: label}
	}
	saved.Key = raw
	return saved, nil
}

func (s *AuthService) UpdateAPIKeyLabel(ctx context.Context, userID, keyID int32, label string) error {
	if label == "" {
		return fmt.Errorf("%w: label is required", ErrInvalidInput)
	}
	if err := s.Repository.UpdateApiKeyLabel(ctx, db.UpdateApiKeyLabelOpts{
		UserID: userID,
		ID:     keyID,
		Label:  label,
	}); err != nil {
		return fmt.Errorf("update api key label: %w", err)
	}
	return nil
}

func (s *AuthService) DeleteAPIKey(ctx context.Context, userID, keyID int32) error {
	if err := s.Repository.DeleteApiKey(ctx, userID, keyID); err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	return nil
}
