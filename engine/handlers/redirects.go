package handlers

import (
	"errors"
	"net/http"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetTrackRedirectsHandler(store db.TrackRedirectStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		l.Debug().Msg("GetTrackRedirectsHandler: Received request to list track redirects")

		redirects, err := store.ListTrackRedirects(r.Context())
		if err != nil {
			l.Err(err).Msg("GetTrackRedirectsHandler: Failed to list redirects")
			utils.WriteError(w, "failed to get redirects", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, redirects)
	}
}

func CreateTrackRedirectHandler(store db.TrackRedirectStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		l.Debug().Msg("CreateTrackRedirectHandler: Received request to create a track redirect")

		body, err := utils.DecodeBody[struct {
			SourceArtist  string `json:"source_artist"`
			SourceTitle   string `json:"source_title"`
			SourceAlbum   string `json:"source_album"`
			TargetTrackID int32  `json:"target_track_id"`
		}](r)
		if err != nil || body.SourceTitle == "" || body.TargetTrackID == 0 {
			utils.WriteError(w, "source_title and target_track_id must be provided", http.StatusBadRequest)
			return
		}

		redirect, err := store.SaveTrackRedirect(r.Context(), db.SaveTrackRedirectOpts{
			SourceArtist:  body.SourceArtist,
			SourceTitle:   body.SourceTitle,
			SourceAlbum:   body.SourceAlbum,
			TargetTrackID: body.TargetTrackID,
			Origin:        "manual",
		})
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, "target track not found", http.StatusBadRequest)
			return
		}
		if err != nil {
			l.Err(err).Msg("CreateTrackRedirectHandler: Failed to create redirect")
			utils.WriteError(w, "failed to create redirect", http.StatusInternalServerError)
			return
		}

		utils.WriteJSON(w, http.StatusCreated, redirect)
	}
}

func UpdateTrackRedirectHandler(store db.TrackRedirectStore) http.HandlerFunc {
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

		if err := store.SetTrackRedirectEnabled(r.Context(), id, *body.Enabled); errors.Is(err, db.ErrNotFound) {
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

func DeleteTrackRedirectHandler(store db.TrackRedirectStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid redirect id", http.StatusBadRequest)
			return
		}

		if err := store.DeleteTrackRedirect(r.Context(), id); errors.Is(err, db.ErrNotFound) {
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
