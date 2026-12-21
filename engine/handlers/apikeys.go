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

func GenerateApiKeyHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("GenerateApiKeyHandler: Invalid user context")
			return httperr.Unauthorized()
		}

		body, err := decodeBody[struct {
			Label string `json:"label"`
		}](r, "label is required")
		if err != nil || body.Label == "" {
			l.Debug().Msg("GenerateApiKeyHandler: Invalid or missing label in request body")
			return httperr.BadRequest("label is required")
		}

		key, err := auth.CreateAPIKey(ctx, user.ID, body.Label)
		if err != nil {
			l.Error().Err(err).Msg("GenerateApiKeyHandler: Failed to create API key")
			return httperr.Internal("failed to save api key")
		}

		l.Debug().Msgf("GenerateApiKeyHandler: Successfully generated API key ID %d", key.ID)
		httperr.WriteJSON(w, http.StatusCreated, dto.MapCreatedApiKey(key))
		return nil
	})
}

func DeleteApiKeyHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("DeleteApiKeyHandler: Invalid user context")
			return httperr.Unauthorized()
		}

		apiKeyID, err := parseIDParam(r, "id", "invalid id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteApiKeyHandler: Invalid API key ID")
			return err
		}

		if err := auth.DeleteAPIKey(ctx, user.ID, apiKeyID); errors.Is(err, application.ErrNotFound) {
			l.Debug().Msgf("DeleteApiKeyHandler: API key ID %d not found for user %d", apiKeyID, user.ID)
			return httperr.NotFound("api key not found")
		} else if err != nil {
			l.Error().Err(err).Msg("DeleteApiKeyHandler: Failed to delete API key")
			return httperr.Internal("failed to delete api key")
		}

		l.Debug().Msgf("DeleteApiKeyHandler: Successfully deleted API key ID %d", apiKeyID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func GetApiKeysHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("GetApiKeysHandler: Invalid user context")
			return httperr.Unauthorized()
		}

		apiKeys, err := auth.ListAPIKeys(ctx, user.ID)
		if err != nil {
			l.Error().Err(err).Msg("GetApiKeysHandler: Failed to retrieve API keys")
			return httperr.Internal("failed to retrieve api keys")
		}

		l.Debug().Msgf("GetApiKeysHandler: Retrieved %d API keys", len(apiKeys))
		httperr.WriteJSON(w, http.StatusOK, dto.MapApiKeys(apiKeys))
		return nil
	})
}

func UpdateApiKeyLabelHandler(auth *application.AuthService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("UpdateApiKeyLabelHandler: Invalid user context")
			return httperr.Unauthorized()
		}

		apiKeyID, err := parseIDParam(r, "id", "invalid id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateApiKeyLabelHandler: Invalid API key ID")
			return err
		}

		body, err := decodeBody[struct {
			Label string `json:"label"`
		}](r, "label is required")
		if err != nil || body.Label == "" {
			l.Debug().Msg("UpdateApiKeyLabelHandler: Invalid or missing label in request body")
			return httperr.BadRequest("label is required")
		}

		if err := auth.UpdateAPIKeyLabel(ctx, user.ID, apiKeyID, body.Label); errors.Is(err, application.ErrNotFound) {
			l.Debug().Msgf("UpdateApiKeyLabelHandler: API key ID %d not found for user %d", apiKeyID, user.ID)
			return httperr.NotFound("api key not found")
		} else if err != nil {
			l.Error().Err(err).Msg("UpdateApiKeyLabelHandler: Failed to update API key label")
			return httperr.Internal("failed to update api key label")
		}

		l.Debug().Msgf("UpdateApiKeyLabelHandler: Successfully updated label for API key ID %d", apiKeyID)
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
