package application

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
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
func (s *CatalogService) BackfillArtistCountries(ctx context.Context) error {
	state := s.BackfillState
	if state == nil {
		state = NewArtistCountryBackfillState()
	}
	state.setActive(true)
	defer state.setActive(false)

	if s.MusicBrainz == nil {
		return fmt.Errorf("BackfillArtistCountries: musicbrainz caller not configured")
	}
	mbzCaller := s.MusicBrainz
	store := s.Repository

	var from int32 = 0

	for {
		if ctx.Err() != nil {
			return nil
		}
		artists, err := store.ArtistsWithoutCountry(ctx, from)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("BackfillArtistCountries: failed to fetch artists for country backfill: %w", err)
		}

		if len(artists) == 0 {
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
				var mbzArtist *ports.MusicBrainzArtist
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
					continue
				}
				country = mbzArtist.CountryCode()
				source = db.InformationSourceMusicBrainz
			} else {
				if artist.ListenCount < artistCountryMinListensForSearch {
					continue
				}

				var results []*ports.MusicBrainzArtist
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

			_ = store.UpdateArtist(ctx, db.UpdateArtistOpts{
				ID:            artist.ID,
				Country:       country,
				CountrySource: source,
			})
		}
	}
}

func (s *CatalogService) BackfillTrackDurationsFromMusicBrainz(ctx context.Context) error {
	if s.MusicBrainz == nil {
		return fmt.Errorf("BackfillTrackDurationsFromMusicBrainz: musicbrainz caller not configured")
	}
	store := s.Repository
	mbzCaller := s.MusicBrainz

	var from int32 = 0

	for {
		tracks, err := store.GetTracksWithNoDurationButHaveMbzID(ctx, from)
		if err != nil {
			return fmt.Errorf("BackfillTrackDurationsFromMusicBrainz: failed to fetch tracks for duration backfill: %w", err)
		}

		// nil, nil means no more results
		if len(tracks) == 0 {
			return nil
		}

		for _, track := range tracks {
			from = track.ID

			if track.MbzID == nil || *track.MbzID == uuid.Nil {
				continue
			}

			mbzTrack, err := mbzCaller.GetTrack(ctx, *track.MbzID)
			if err != nil {
				continue
			}

			if mbzTrack.LengthMs <= 0 {
				continue
			}

			durationSeconds := int32(mbzTrack.LengthMs / 1000)

			_ = store.UpdateTrack(ctx, db.UpdateTrackOpts{
				ID:       track.ID,
				Duration: durationSeconds,
			})
		}
	}
}
