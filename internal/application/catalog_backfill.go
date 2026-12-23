package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

var (
	artistResolutionRetryInitial = 5 * time.Second
	artistResolutionRetryMax     = 5 * time.Minute
)

type ArtistCountryBackfillState struct {
	mu     sync.Mutex
	active bool
	rerun  bool
}

func NewArtistCountryBackfillState() *ArtistCountryBackfillState {
	return &ArtistCountryBackfillState{}
}

func (s *ArtistCountryBackfillState) Running() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *ArtistCountryBackfillState) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active {
		s.rerun = true
		return false
	}
	s.active = true
	return true
}

func (s *ArtistCountryBackfillState) finish() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rerun {
		s.rerun = false
		return true
	}
	s.active = false
	return false
}

func (s *ArtistCountryBackfillState) fail() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = false
	s.rerun = false
}

func (s *CatalogService) backfillState() *ArtistCountryBackfillState {
	if s.BackfillState == nil {
		return NewArtistCountryBackfillState()
	}
	return s.BackfillState
}

func (s *CatalogService) BackfillArtistCountries(ctx context.Context) error {
	state := s.backfillState()
	if !state.begin() {
		return nil
	}
	return s.backfillArtistCountriesLoop(ctx, state)
}

func (s *CatalogService) triggerArtistResolutionBackfill() {
	if s.MusicBrainz == nil {
		return
	}
	state := s.backfillState()
	if !state.begin() {
		return
	}
	ctx := s.Lifecycle
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		_ = s.backfillArtistCountriesLoop(ctx, state)
	}()
}

func (s *CatalogService) backfillArtistCountriesLoop(ctx context.Context, state *ArtistCountryBackfillState) error {
	if s.MusicBrainz == nil {
		state.fail()
		return fmt.Errorf("BackfillArtistCountries: musicbrainz caller not configured")
	}
	backoff := artistResolutionRetryInitial
	for {
		if contextDone(ctx) {
			state.fail()
			return nil
		}
		retry, retryAfter, err := backfillArtistResolutionPass(ctx, s.MusicBrainz, s.Repository)
		if err != nil {
			state.fail()
			return err
		}
		if contextDone(ctx) {
			state.fail()
			return nil
		}
		if retry {
			delay := artistResolutionRetryDelay(backoff, artistResolutionRetryMax, retryAfter)
			if !waitForArtistResolutionRetry(ctx, delay) {
				state.fail()
				return nil
			}
			backoff = nextArtistResolutionRetry(backoff, artistResolutionRetryMax)
			continue
		}
		if !state.finish() {
			return nil
		}
		backoff = artistResolutionRetryInitial
	}
}

func backfillArtistResolutionPass(ctx context.Context, mbzCaller ports.MusicBrainzCaller, store ports.CatalogRepository) (bool, time.Duration, error) {
	var from int32
	retry := false
	var retryAfter time.Duration
	for {
		if contextDone(ctx) {
			return false, 0, nil
		}
		artists, err := store.ArtistsWithoutCountry(ctx, from)
		if err != nil {
			if contextDone(ctx) {
				return false, 0, nil
			}
			return false, 0, fmt.Errorf("BackfillArtistCountries: failed to fetch artists for country backfill: %w", err)
		}
		if len(artists) == 0 {
			return retry, retryAfter, nil
		}
		for _, artist := range artists {
			from = artist.ID
			if contextDone(ctx) {
				return false, 0, nil
			}
			outcome := resolveArtistResolution(ctx, mbzCaller, artist)
			if contextDone(ctx) {
				return false, 0, nil
			}
			if outcome.transient {
				retry = true
				if outcome.retryAfter > retryAfter {
					retryAfter = outcome.retryAfter
				}
				continue
			}
			if err := store.UpdateArtist(ctx, *outcome.update); err != nil {
				if contextDone(ctx) {
					return false, 0, nil
				}
				return false, 0, fmt.Errorf("BackfillArtistCountries: update artist %d: %w", artist.ID, err)
			}
		}
	}
}

type artistResolutionOutcome struct {
	update     *db.UpdateArtistOpts
	transient  bool
	retryAfter time.Duration
}

func resolveArtistResolution(ctx context.Context, mbzCaller ports.MusicBrainzCaller, artist *models.Artist) artistResolutionOutcome {
	if artist.MbzID != nil && *artist.MbzID != uuid.Nil {
		return resolveArtistByMBID(ctx, mbzCaller, artist)
	}
	return resolveArtistBySearch(ctx, mbzCaller, artist)
}

func resolveArtistByMBID(ctx context.Context, mbzCaller ports.MusicBrainzCaller, artist *models.Artist) artistResolutionOutcome {
	mbzArtist, err := mbzCaller.GetArtist(ctx, *artist.MbzID)
	if err != nil {
		if contextDone(ctx) {
			return artistResolutionOutcome{}
		}
		return artistResolutionOutcome{transient: true, retryAfter: artistResolutionRetryAfter(err)}
	}
	if mbzArtist == nil {
		return artistResolutionOutcome{transient: true}
	}
	country := mbzArtist.CountryCode()
	if country == "" {
		reason := models.ArtistResolutionReasonNoCountry
		return artistResolutionOutcome{update: &db.UpdateArtistOpts{
			ID:               artist.ID,
			ResolutionStatus: models.ArtistResolutionNeedsReview,
			ResolutionReason: &reason,
		}}
	}
	return artistResolutionOutcome{update: &db.UpdateArtistOpts{
		ID:               artist.ID,
		Country:          country,
		CountrySource:    db.InformationSourceMusicBrainz,
		ResolutionStatus: models.ArtistResolutionResolved,
	}}
}

func resolveArtistBySearch(ctx context.Context, mbzCaller ports.MusicBrainzCaller, artist *models.Artist) artistResolutionOutcome {
	results, err := mbzCaller.SearchArtists(ctx, artist.Name)
	if err != nil {
		if contextDone(ctx) {
			return artistResolutionOutcome{}
		}
		return artistResolutionOutcome{transient: true, retryAfter: artistResolutionRetryAfter(err)}
	}
	matches := exactArtistMatches(results, artist.Name)
	if len(matches) > 1 {
		reason := models.ArtistResolutionReasonAmbiguous
		return artistResolutionOutcome{update: &db.UpdateArtistOpts{
			ID:               artist.ID,
			ResolutionStatus: models.ArtistResolutionNeedsReview,
			ResolutionReason: &reason,
		}}
	}
	if len(matches) == 0 {
		reason := models.ArtistResolutionReasonNotFound
		return artistResolutionOutcome{update: &db.UpdateArtistOpts{
			ID:               artist.ID,
			ResolutionStatus: models.ArtistResolutionNeedsReview,
			ResolutionReason: &reason,
		}}
	}
	match := matches[0]
	mbid, err := uuid.Parse(match.ID)
	if err != nil || mbid == uuid.Nil {
		return artistResolutionOutcome{transient: true}
	}
	country := match.CountryCode()
	if country == "" {
		reason := models.ArtistResolutionReasonNoCountry
		return artistResolutionOutcome{update: &db.UpdateArtistOpts{
			ID:               artist.ID,
			MusicBrainzID:    mbid,
			ResolutionStatus: models.ArtistResolutionNeedsReview,
			ResolutionReason: &reason,
		}}
	}
	return artistResolutionOutcome{update: &db.UpdateArtistOpts{
		ID:               artist.ID,
		MusicBrainzID:    mbid,
		Country:          country,
		CountrySource:    db.InformationSourceSearch,
		ResolutionStatus: models.ArtistResolutionResolved,
	}}
}

func exactArtistMatches(results []*ports.MusicBrainzArtist, name string) []*ports.MusicBrainzArtist {
	trimmedName := strings.TrimSpace(name)
	matches := make([]*ports.MusicBrainzArtist, 0)
	seen := make(map[uuid.UUID]bool)
	for _, result := range results {
		if result == nil || !strings.EqualFold(strings.TrimSpace(result.Name), trimmedName) {
			continue
		}
		id, err := uuid.Parse(result.ID)
		if err == nil && id != uuid.Nil {
			if seen[id] {
				continue
			}
			seen[id] = true
		}
		matches = append(matches, result)
	}
	return matches
}

func artistResolutionRetryAfter(err error) time.Duration {
	var httpErr *ports.MusicBrainzHTTPError
	if errors.As(err, &httpErr) && httpErr.RetryAfter > 0 {
		return httpErr.RetryAfter
	}
	return 0
}

func artistResolutionRetryDelay(backoff, max, retryAfter time.Duration) time.Duration {
	if backoff > max {
		backoff = max
	}
	if retryAfter > backoff {
		return retryAfter
	}
	return backoff
}

func nextArtistResolutionRetry(current, max time.Duration) time.Duration {
	if current <= 0 {
		return 0
	}
	if current >= max {
		return max
	}
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func contextDone(ctx context.Context) bool {
	return ctx.Err() != nil
}

func waitForArtistResolutionRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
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
