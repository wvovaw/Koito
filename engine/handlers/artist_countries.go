package handlers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

type ArtistCountriesResponse struct {
	Countries          []db.ArtistCountryCount `json:"countries"`
	UnknownArtistCount int64                   `json:"unknown_artist_count"`
	// Сколько артистов с MusicBrainz ID ещё ждут определения страны и идёт ли
	// дозаправка прямо сейчас: пока она активна, часть unknown — это очередь, а
	// не артисты без страны.
	PendingArtistCount int64 `json:"pending_artist_count"`
	BackfillActive     bool  `json:"country_backfill_active"`
}

func noTimeframeParams(r *http.Request) bool {
	q := r.URL.Query()
	return q.Get("period") == "" && q.Get("year") == "" && q.Get("month") == "" &&
		q.Get("week") == "" && q.Get("from") == "" && q.Get("to") == ""
}

func GetArtistCountryCountsHandler(store db.ArtistStore, backfillState *application.ArtistCountryBackfillState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("GetArtistCountryCountsHandler: Received request to retrieve artist country counts")

		tf := TimeframeFromRequest(r)
		if noTimeframeParams(r) {
			tf.Period = db.PeriodAllTime
		}

		counts, unknown, err := store.GetArtistCountryCounts(ctx, tf)
		if err != nil {
			l.Err(err).Msg("GetArtistCountryCountsHandler: Failed to retrieve artist country counts")
			utils.WriteError(w, "failed to get artist countries", http.StatusBadRequest)
			return
		}
		if counts == nil {
			counts = []db.ArtistCountryCount{}
		}

		pending, err := store.CountArtistsPendingCountry(ctx)
		if err != nil {
			l.Err(err).Msg("GetArtistCountryCountsHandler: Failed to count artists pending country")
			utils.WriteError(w, "failed to get artist countries", http.StatusBadRequest)
			return
		}

		utils.WriteJSON(w, http.StatusOK, ArtistCountriesResponse{
			Countries:          counts,
			UnknownArtistCount: unknown,
			PendingArtistCount: pending,
			BackfillActive:     backfillState.Running(),
		})
	}
}

func GetArtistsByCountryHandler(store db.ArtistStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		raw := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "country")))
		country := strings.ToUpper(raw)
		valid := raw == db.ArtistCountryUnknown ||
			(len(country) == 2 && country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z')
		if !valid {
			utils.WriteError(w, "invalid country", http.StatusBadRequest)
			return
		}
		if raw == db.ArtistCountryUnknown {
			country = db.ArtistCountryUnknown
		}

		l.Debug().Msgf("GetArtistsByCountryHandler: Received request for country %s", country)

		opts := OptsFromRequest(r)
		if noTimeframeParams(r) {
			opts.Timeframe = db.Timeframe{Period: db.PeriodAllTime}
		}

		result, err := store.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
			GetItemsOpts: opts,
			Country:      country,
			Query:        r.URL.Query().Get("q"),
		})
		if err != nil {
			l.Err(err).Msg("GetArtistsByCountryHandler: Failed to retrieve artists by country")
			utils.WriteError(w, "failed to get artists", http.StatusBadRequest)
			return
		}

		utils.WriteJSON(w, http.StatusOK, result)
	}
}
