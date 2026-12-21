package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

func GenerateApiKeyHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("GenerateApiKeyHandler: Invalid user context")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		body, err := utils.DecodeBody[struct {
			Label string `json:"label"`
		}](r)
		if err != nil || body.Label == "" {
			l.Debug().Msg("GenerateApiKeyHandler: Invalid or missing label in request body")
			utils.WriteError(w, "label is required", http.StatusBadRequest)
			return
		}

		key, err := auth.CreateAPIKey(ctx, user.ID, body.Label)
		if err != nil {
			l.Error().Err(err).Msg("GenerateApiKeyHandler: Failed to create API key")
			utils.WriteError(w, "failed to save api key", http.StatusInternalServerError)
			return
		}

		l.Debug().Msgf("GenerateApiKeyHandler: Successfully generated API key ID %d", key.ID)
		utils.WriteJSON(w, http.StatusCreated, dto.MapCreatedApiKey(key))
	}
}

func DeleteApiKeyHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("DeleteApiKeyHandler: Invalid user context")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		apiKeyID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("DeleteApiKeyHandler: Invalid API key ID")
			utils.WriteError(w, "invalid id", http.StatusBadRequest)
			return
		}

		if err := auth.DeleteAPIKey(ctx, user.ID, apiKeyID); errors.Is(err, application.ErrNotFound) {
			l.Debug().Msgf("DeleteApiKeyHandler: API key ID %d not found for user %d", apiKeyID, user.ID)
			utils.WriteError(w, "api key not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Error().Err(err).Msg("DeleteApiKeyHandler: Failed to delete API key")
			utils.WriteError(w, "failed to delete api key", http.StatusInternalServerError)
			return
		}

		l.Debug().Msgf("DeleteApiKeyHandler: Successfully deleted API key ID %d", apiKeyID)
		w.WriteHeader(http.StatusNoContent)
	}
}

func GetApiKeysHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("GetApiKeysHandler: Invalid user context")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		apiKeys, err := auth.ListAPIKeys(ctx, user.ID)
		if err != nil {
			l.Error().Err(err).Msg("GetApiKeysHandler: Failed to retrieve API keys")
			utils.WriteError(w, "failed to retrieve api keys", http.StatusInternalServerError)
			return
		}

		l.Debug().Msgf("GetApiKeysHandler: Retrieved %d API keys", len(apiKeys))
		utils.WriteJSON(w, http.StatusOK, dto.MapApiKeys(apiKeys))
	}
}

func UpdateApiKeyLabelHandler(auth *application.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			l.Debug().Msg("UpdateApiKeyLabelHandler: Invalid user context")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		apiKeyID, err := utils.ParseIDParam(r, "id")
		if err != nil {
			l.Debug().AnErr("error", err).Msg("UpdateApiKeyLabelHandler: Invalid API key ID")
			utils.WriteError(w, "invalid id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Label string `json:"label"`
		}](r)
		if err != nil || body.Label == "" {
			l.Debug().Msg("UpdateApiKeyLabelHandler: Invalid or missing label in request body")
			utils.WriteError(w, "label is required", http.StatusBadRequest)
			return
		}

		if err := auth.UpdateAPIKeyLabel(ctx, user.ID, apiKeyID, body.Label); errors.Is(err, application.ErrNotFound) {
			l.Debug().Msgf("UpdateApiKeyLabelHandler: API key ID %d not found for user %d", apiKeyID, user.ID)
			utils.WriteError(w, "api key not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Error().Err(err).Msg("UpdateApiKeyLabelHandler: Failed to update API key label")
			utils.WriteError(w, "failed to update api key label", http.StatusInternalServerError)
			return
		}

		l.Debug().Msgf("UpdateApiKeyLabelHandler: Successfully updated label for API key ID %d", apiKeyID)
		w.WriteHeader(http.StatusNoContent)
	}
}
