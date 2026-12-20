package catalog

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
)

var artistCountryRetryPause = 5 * time.Second

const artistCountryMaxAttempts = 3

const artistCountryMinListensForSearch = 5

// ArtistCountryBackfillState tracks whether a backfill is currently running.
type ArtistCountryBackfillState struct {
	active atomic.Bool
}

func NewArtistCountryBackfillState() *ArtistCountryBackfillState {
	return &ArtistCountryBackfillState{}
}

// Running сообщает, идёт ли сейчас дозаправка стран.
// Пока она идёт, у части артистов страна ещё не определена, и клиент показывает
// прогресс вместо того, чтобы выдавать их за артистов без страны.
func (s *ArtistCountryBackfillState) Running() bool {
	return s != nil && s.active.Load()
}

func (s *ArtistCountryBackfillState) setActive(active bool) {
	if s != nil {
		s.active.Store(active)
	}
}

// BackfillArtistCountries определяет страну для артистов с MusicBrainz ID и
// для артистов без ID с достаточным числом прослушиваний, у которых страна
// ещё не определялась (country_source IS NULL).
// Вызывается один раз при старте.
func BackfillArtistCountries(ctx context.Context, store db.ArtistStore, mbzCaller mbz.MusicBrainzCaller, state *ArtistCountryBackfillState) error {
	state.setActive(true)
	defer state.setActive(false)

	l := logger.FromContext(ctx)
	l.Info().Msg("BackfillArtistCountries: Starting backfill of artist countries from MusicBrainz")

	var from int32 = 0

	for {
		if ctx.Err() != nil {
			return nil
		}
		l.Debug().Int32("ID", from).Msg("BackfillArtistCountries: Fetching artists to backfill from ID")
		artists, err := store.ArtistsWithoutCountry(ctx, from)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("BackfillArtistCountries: failed to fetch artists for country backfill: %w", err)
		}

		if len(artists) == 0 {
			if from == 0 {
				l.Info().Msg("BackfillArtistCountries: No artists need updating. Skipping backfill...")
			} else {
				l.Info().Msg("BackfillArtistCountries: Backfill complete")
			}
			return nil
		}

		for _, artist := range artists {
			from = artist.ID
			if ctx.Err() != nil {
				return nil
			}
			var country string
			var source db.InformationSource
			if artist.MbzID != nil && *artist.MbzID != uuid.Nil {
				l.Debug().
					Str("name", artist.Name).
					Str("mbz_id", artist.MbzID.String()).
					Msg("BackfillArtistCountries: Backfilling country from MusicBrainz")

				var mbzArtist *mbz.MusicBrainzArtist
				for attempt := 1; attempt <= artistCountryMaxAttempts; attempt++ {
					mbzArtist, err = mbzCaller.GetArtist(ctx, *artist.MbzID)
					if err == nil {
						break
					}
					if ctx.Err() != nil {
						return nil
					}
					if attempt == artistCountryMaxAttempts {
						break
					}
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(artistCountryRetryPause):
					}
				}
				if err != nil {
					l.Warn().Err(err).
						Str("name", artist.Name).
						Msg("BackfillArtistCountries: Failed to fetch artist from MusicBrainz, skipping")
					continue
				}
				country = mbzArtist.CountryCode()
				source = db.InformationSourceMusicBrainz
			} else {
				if artist.ListenCount < artistCountryMinListensForSearch {
					continue
				}
				l.Debug().
					Str("name", artist.Name).
					Msg("BackfillArtistCountries: Searching country by artist name")

				var results []*mbz.MusicBrainzArtist
				for attempt := 1; attempt <= artistCountryMaxAttempts; attempt++ {
					results, err = mbzCaller.SearchArtists(ctx, artist.Name)
					if err == nil {
						break
					}
					if ctx.Err() != nil {
						return nil
					}
					if attempt == artistCountryMaxAttempts {
						break
					}
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(artistCountryRetryPause):
					}
				}
				if err != nil {
					l.Warn().Err(err).
						Str("name", artist.Name).
						Msg("BackfillArtistCountries: Failed to search artist on MusicBrainz, skipping")
					continue
				}
				countries := map[string]bool{}
				for _, result := range results {
					if result == nil || !strings.EqualFold(strings.TrimSpace(result.Name), strings.TrimSpace(artist.Name)) {
						continue
					}
					if code := result.CountryCode(); code != "" {
						countries[code] = true
					}
				}
				if len(countries) > 1 {
					continue
				}
				for code := range countries {
					country = code
				}
				source = db.InformationSourceSearch
			}

			err = store.UpdateArtist(ctx, db.UpdateArtistOpts{
				ID:            artist.ID,
				Country:       country,
				CountrySource: source,
			})
			if err != nil {
				l.Err(err).
					Str("name", artist.Name).
					Msg("BackfillArtistCountries: Failed to update artist country")
			} else {
				l.Info().
					Str("name", artist.Name).
					Str("country", country).
					Msg("BackfillArtistCountries: Artist country backfilled successfully")
			}
		}
	}
}
