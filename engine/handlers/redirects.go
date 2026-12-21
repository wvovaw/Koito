package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/utils"
)

func GetTrackRedirectsHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		l.Debug().Msg("GetTrackRedirectsHandler: Received request to list track redirects")

		redirects, err := svc.ListTrackRedirects(r.Context())
		if err != nil {
			l.Err(err).Msg("GetTrackRedirectsHandler: Failed to list redirects")
			utils.WriteError(w, "failed to get redirects", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, dto.MapTrackRedirects(redirects))
	}
}

func UpdateTrackRedirectHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid redirect id", http.StatusBadRequest)
			return
		}

		body, err := utils.DecodeBody[struct {
			Enabled *bool `json:"enabled"`
		}](r)
		if err != nil || body.Enabled == nil {
			utils.WriteError(w, "enabled must be provided", http.StatusBadRequest)
			return
		}

		if err := svc.SetTrackRedirectEnabled(r.Context(), id, *body.Enabled); errors.Is(err, application.ErrNotFound) {
			utils.WriteError(w, "redirect not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Err(err).Msg("UpdateTrackRedirectHandler: Failed to update redirect")
			utils.WriteError(w, "failed to update redirect", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func DeleteTrackRedirectHandler(svc *application.CatalogService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid redirect id", http.StatusBadRequest)
			return
		}

		if err := svc.DeleteTrackRedirect(r.Context(), id); errors.Is(err, application.ErrNotFound) {
			utils.WriteError(w, "redirect not found", http.StatusNotFound)
			return
		} else if err != nil {
			l.Err(err).Msg("DeleteTrackRedirectHandler: Failed to delete redirect")
			utils.WriteError(w, "failed to delete redirect", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
