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

func GetTrackRedirectsHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())
		l.Debug().Msg("GetTrackRedirectsHandler: Received request to list track redirects")

		redirects, err := svc.ListTrackRedirects(r.Context())
		if err != nil {
			l.Err(err).Msg("GetTrackRedirectsHandler: Failed to list redirects")
			return httperr.Internal("failed to get redirects")
		}
		httperr.WriteJSON(w, http.StatusOK, dto.MapTrackRedirects(redirects))
		return nil
	})
}

func UpdateTrackRedirectHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())
		id, err := parseIDParam(r, "id", "invalid redirect id")
		if err != nil {
			return err
		}

		body, err := decodeBody[struct {
			Enabled *bool `json:"enabled"`
		}](r, "enabled must be provided")
		if err != nil || body.Enabled == nil {
			return httperr.BadRequest("enabled must be provided")
		}

		if err := svc.SetTrackRedirectEnabled(r.Context(), id, *body.Enabled); errors.Is(err, application.ErrNotFound) {
			return httperr.NotFound("redirect not found")
		} else if err != nil {
			l.Err(err).Msg("UpdateTrackRedirectHandler: Failed to update redirect")
			return httperr.Internal("failed to update redirect")
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

func DeleteTrackRedirectHandler(svc *application.CatalogService) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())
		id, err := parseIDParam(r, "id", "invalid redirect id")
		if err != nil {
			return err
		}

		if err := svc.DeleteTrackRedirect(r.Context(), id); errors.Is(err, application.ErrNotFound) {
			return httperr.NotFound("redirect not found")
		} else if err != nil {
			l.Err(err).Msg("DeleteTrackRedirectHandler: Failed to delete redirect")
			return httperr.Internal("failed to delete redirect")
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}
