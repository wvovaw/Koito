package handlers

import (
	"context"
	"io"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

// ExportService is the narrow application dependency used by ExportHandler.
type ExportService interface {
	ExportData(ctx context.Context, user *models.User, out io.Writer) error
}

// lazyExportWriter sets export headers and status only on the first write so
// preparation errors can still produce a clean JSON error response.
type lazyExportWriter struct {
	w       http.ResponseWriter
	started bool
}

func (l *lazyExportWriter) Write(p []byte) (int, error) {
	if !l.started {
		l.started = true
		l.w.Header().Set("Content-Type", "application/json")
		l.w.Header().Set("Content-Disposition", `attachment; filename="koito_export.json"`)
		l.w.WriteHeader(http.StatusOK)
	}
	return l.w.Write(p)
}

func ExportHandler(svc ExportService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)
		l.Debug().Msg("ExportHandler: Received request for export file")
		u := middleware.GetUserFromContext(ctx)
		if u == nil {
			l.Debug().Msg("ExportHandler: Unauthorized access")
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		out := &lazyExportWriter{w: w}
		err := svc.ExportData(ctx, u, out)
		if err != nil {
			l.Err(err).Msg("ExportHandler: Failed to create export file")
			if out.started {
				l.Warn().Msg("ExportHandler: Aborting export after response already started")
				return
			}
			utils.WriteError(w, "failed to create export file", http.StatusInternalServerError)
			return
		}
	}
}
