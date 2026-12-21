package handlers

import (
	"context"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/dto"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

func interestHandler(
	entity string,
	fetch func(context.Context, int32, int) ([]dto.InterestBucket, error),
) http.HandlerFunc {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		id, err := parseIDParam(r, "id", "invalid "+entity+" id")
		if err != nil {
			l.Debug().AnErr("error", err).Msgf("GetInterestHandler: Invalid %s id", entity)
			return err
		}

		buckets, err := parseBuckets(r)
		if err != nil {
			l.Debug().Msg("GetInterestHandler: Invalid buckets parameter")
			return err
		}

		interest, err := fetch(ctx, id, buckets)
		if err != nil {
			l.Err(err).Msg("GetInterestHandler: Failed to query interest")
			return httperr.Internal("failed to retrieve interest")
		}

		httperr.WriteJSON(w, http.StatusOK, interest)
		return nil
	})
}
