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

type ArtistResolutionBackfillState struct {
	mu     sync.Mutex
	active bool
	rerun  bool
}

func NewArtistResolutionBackfillState() *ArtistResolutionBackfillState {
	return &ArtistResolutionBackfillState{}
}

func (s *ArtistResolutionBackfillState) Running() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *ArtistResolutionBackfillState) tryStart() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active {
		s.rerun = true
		return false
	}
	s.active = true
	return true
}

func (s *ArtistResolutionBackfillState) releaseAndShouldRerun() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rerun {
		s.rerun = false
		return true
	}
	s.active = false
	return false
}

func (s *ArtistResolutionBackfillState) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = false
	s.rerun = false
}

func (s *CatalogService) backfillState() *ArtistResolutionBackfillState {
	if s.BackfillState == nil {
		return NewArtistResolutionBackfillState()
	}
	return s.BackfillState
}

func (s *CatalogService) candidateBackfillState() *ArtistResolutionBackfillState {
	if s.CandidateBackfillState == nil {
		return NewArtistResolutionBackfillState()
	}
	return s.CandidateBackfillState
}

func (s *CatalogService) BackfillArtistResolution(ctx context.Context) error {
	state := s.backfillState()
	if !state.tryStart() {
		return nil
	}
	return s.backfillArtistResolutionLoop(ctx, state)
}

func (s *CatalogService) triggerArtistResolutionBackfill() {
	if s.MusicBrainz == nil {
		return
	}
	state := s.backfillState()
	if !state.tryStart() {
		return
	}
	ctx := s.Lifecycle
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		_ = s.backfillArtistResolutionLoop(ctx, state)
	}()
}

func (s *CatalogService) backfillArtistResolutionLoop(ctx context.Context, state *ArtistResolutionBackfillState) error {
	defer state.reset()
	if s.MusicBrainz == nil {
		return fmt.Errorf("BackfillArtistResolution: musicbrainz caller not configured")
	}
	backoff := artistResolutionRetryInitial
	for {
		if contextDone(ctx) {
			return nil
		}
		retry, retryAfter, passErr := backfillArtistResolutionPass(ctx, s.MusicBrainz, s.Repository)
		if passErr != nil {
			return passErr
		}
		if contextDone(ctx) {
			return nil
		}
		if retry {
			delay := artistResolutionRetryDelay(backoff, artistResolutionRetryMax, retryAfter)
			if !waitForArtistResolutionRetry(ctx, delay) {
				return nil
			}
			backoff = nextArtistResolutionRetry(backoff, artistResolutionRetryMax)
			continue
		}
		if !state.releaseAndShouldRerun() {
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
		artists, err := store.ArtistsPendingResolution(ctx, from)
		if err != nil {
			if contextDone(ctx) {
				return false, 0, nil
			}
			return false, 0, fmt.Errorf("BackfillArtistResolution: failed to fetch artists for resolution backfill: %w", err)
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
				if errors.Is(err, db.ErrConflict) {
					review := artistAmbiguousUpdate(artist.ID, uuid.Nil, outcome.conflictCandidates)
					if reviewErr := store.UpdateArtist(ctx, review); reviewErr != nil {
						if contextDone(ctx) {
							return false, 0, nil
						}
						return false, 0, fmt.Errorf("BackfillArtistResolution: mark artist %d ambiguous: %w", artist.ID, reviewErr)
					}
					continue
				}
				return false, 0, fmt.Errorf("BackfillArtistResolution: update artist %d: %w", artist.ID, err)
			}
		}
	}
}

func (s *CatalogService) BackfillArtistResolutionCandidates(ctx context.Context) error {
	state := s.candidateBackfillState()
	if !state.tryStart() {
		return nil
	}
	return s.backfillArtistResolutionCandidatesLoop(ctx, state)
}

func (s *CatalogService) backfillArtistResolutionCandidatesLoop(ctx context.Context, state *ArtistResolutionBackfillState) error {
	defer state.reset()
	if s.MusicBrainz == nil {
		return fmt.Errorf("BackfillArtistResolutionCandidates: musicbrainz caller not configured")
	}
	backoff := artistResolutionRetryInitial
	for {
		if contextDone(ctx) {
			return nil
		}
		retry, retryAfter, passErr := backfillArtistResolutionCandidatesPass(ctx, s.MusicBrainz, s.Repository)
		if passErr != nil {
			return passErr
		}
		if contextDone(ctx) {
			return nil
		}
		if retry {
			delay := artistResolutionRetryDelay(backoff, artistResolutionRetryMax, retryAfter)
			if !waitForArtistResolutionRetry(ctx, delay) {
				return nil
			}
			backoff = nextArtistResolutionRetry(backoff, artistResolutionRetryMax)
			continue
		}
		if !state.releaseAndShouldRerun() {
			return nil
		}
		backoff = artistResolutionRetryInitial
	}
}

func backfillArtistResolutionCandidatesPass(ctx context.Context, mbzCaller ports.MusicBrainzCaller, store ports.CatalogRepository) (bool, time.Duration, error) {
	var from int32
	retry := false
	var retryAfter time.Duration
	for {
		if contextDone(ctx) {
			return false, 0, nil
		}
		artists, err := store.ArtistsMissingResolutionCandidates(ctx, from)
		if err != nil {
			if contextDone(ctx) {
				return false, 0, nil
			}
			return false, 0, fmt.Errorf("BackfillArtistResolutionCandidates: failed to fetch artists for candidates backfill: %w", err)
		}
		if len(artists) == 0 {
			return retry, retryAfter, nil
		}
		for _, artist := range artists {
			from = artist.ID
			if contextDone(ctx) {
				return false, 0, nil
			}
			outcome := fetchArtistResolutionCandidates(ctx, mbzCaller, artist)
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
			if outcome.update == nil {
				continue
			}
			if err := store.UpdateArtist(ctx, *outcome.update); err != nil {
				if contextDone(ctx) {
					return false, 0, nil
				}
				return false, 0, fmt.Errorf("BackfillArtistResolutionCandidates: update artist %d: %w", artist.ID, err)
			}
		}
	}
}

func fetchArtistResolutionCandidates(ctx context.Context, mbzCaller ports.MusicBrainzCaller, artist *models.Artist) artistResolutionOutcome {
	results, err := mbzCaller.SearchArtists(ctx, artist.Name)
	if err != nil {
		switch classifyMusicBrainzError(ctx, err) {
		case musicBrainzErrorCanceled:
			return artistResolutionOutcome{}
		case musicBrainzErrorTransient:
			return artistResolutionOutcome{transient: true, retryAfter: artistResolutionRetryAfter(err)}
		default:
			opts := artistResolutionCandidatesUpdate(artist.ID, []models.ArtistResolutionCandidate{}, time.Now())
			return artistResolutionOutcome{update: &opts}
		}
	}
	matches := exactArtistMatches(results, artist.Name)
	opts := artistResolutionCandidatesUpdate(artist.ID, resolutionCandidatesFromMatches(matches), time.Now())
	return artistResolutionOutcome{update: &opts}
}

type artistResolutionOutcome struct {
	update             *db.UpdateArtistOpts
	transient          bool
	retryAfter         time.Duration
	conflictCandidates []models.ArtistResolutionCandidate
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
		return artistResolutionErrorOutcome(ctx, err, artist)
	}
	if mbzArtist == nil {
		return artistResolutionOutcome{transient: true}
	}
	opts := artistResolutionUpdate(artist.ID, *artist.MbzID, mbzArtist.CountryCode(), db.InformationSourceMusicBrainz)
	return artistResolutionOutcome{update: &opts}
}

func resolveArtistBySearch(ctx context.Context, mbzCaller ports.MusicBrainzCaller, artist *models.Artist) artistResolutionOutcome {
	results, err := mbzCaller.SearchArtists(ctx, artist.Name)
	if err != nil {
		return artistResolutionErrorOutcome(ctx, err, artist)
	}
	matches := exactArtistMatches(results, artist.Name)
	if len(matches) > 1 {
		return artistAmbiguousOutcome(artist, resolutionCandidatesFromMatches(matches))
	}
	if len(matches) == 0 {
		return artistReviewOutcome(artist, models.ArtistResolutionReasonNotFound)
	}
	match := matches[0]
	mbid, err := uuid.Parse(match.ID)
	if err != nil || mbid == uuid.Nil {
		return artistReviewOutcome(artist, models.ArtistResolutionReasonNotFound)
	}
	opts := artistResolutionUpdate(artist.ID, mbid, match.CountryCode(), db.InformationSourceSearch)
	return artistResolutionOutcome{
		update:             &opts,
		conflictCandidates: resolutionCandidatesFromMatches(matches),
	}
}

func artistAmbiguousOutcome(artist *models.Artist, candidates []models.ArtistResolutionCandidate) artistResolutionOutcome {
	update := artistAmbiguousUpdate(artist.ID, uuid.Nil, candidates)
	return artistResolutionOutcome{update: &update}
}

func artistAmbiguousUpdate(id int32, mbid uuid.UUID, candidates []models.ArtistResolutionCandidate) db.UpdateArtistOpts {
	update := artistReviewUpdate(id, mbid, models.ArtistResolutionReasonAmbiguous)
	if candidates != nil {
		update.ResolutionCandidates = &db.ResolutionCandidatesUpdate{
			Candidates: candidates,
			FetchedAt:  time.Now(),
		}
	}
	return update
}

func artistReviewOutcome(artist *models.Artist, reason models.ArtistResolutionReason) artistResolutionOutcome {
	update := artistReviewUpdate(artist.ID, uuid.Nil, reason)
	return artistResolutionOutcome{update: &update}
}

func artistReviewUpdate(id int32, mbid uuid.UUID, reason models.ArtistResolutionReason) db.UpdateArtistOpts {
	return db.UpdateArtistOpts{
		ID:                   id,
		MusicBrainzID:        mbid,
		Resolution:           artistResolutionNeedsReview(reason),
		ResolutionCandidates: clearResolutionCandidates(),
	}
}

func artistResolutionCandidatesUpdate(id int32, candidates []models.ArtistResolutionCandidate, fetchedAt time.Time) db.UpdateArtistOpts {
	return db.UpdateArtistOpts{
		ID: id,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: candidates,
			FetchedAt:  fetchedAt,
		},
	}
}

func resolutionCandidatesFromMatches(matches []*ports.MusicBrainzArtist) []models.ArtistResolutionCandidate {
	candidates := make([]models.ArtistResolutionCandidate, 0, len(matches))
	for _, match := range matches {
		if match == nil {
			continue
		}
		id, err := uuid.Parse(match.ID)
		if err != nil || id == uuid.Nil {
			continue
		}
		aliases := make([]string, 0, len(match.Aliases))
		seenAliases := make(map[string]bool, len(match.Aliases))
		for _, alias := range match.Aliases {
			if alias.Name == "" || seenAliases[alias.Name] {
				continue
			}
			seenAliases[alias.Name] = true
			aliases = append(aliases, alias.Name)
		}
		candidates = append(candidates, models.ArtistResolutionCandidate{
			MbzID:          id,
			Name:           match.Name,
			Disambiguation: match.Disambiguation,
			Country:        match.CountryCode(),
			Area:           match.Area.Name,
			Type:           match.Type,
			Gender:         match.Gender,
			BeginDate:      match.LifeSpan.Begin,
			EndDate:        match.LifeSpan.End,
			Ended:          match.LifeSpan.Ended,
			Score:          match.Score,
			Aliases:        aliases,
			Position:       len(candidates),
		})
	}
	return candidates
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
		if err != nil || id == uuid.Nil {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		matches = append(matches, result)
	}
	return matches
}

type musicBrainzErrorKind int

const (
	musicBrainzErrorCanceled musicBrainzErrorKind = iota
	musicBrainzErrorNotFound
	musicBrainzErrorTransient
	musicBrainzErrorPermanent
)

func classifyMusicBrainzError(ctx context.Context, err error) musicBrainzErrorKind {
	if contextDone(ctx) {
		return musicBrainzErrorCanceled
	}
	if errors.Is(err, ports.ErrMusicBrainzNotFound) {
		return musicBrainzErrorNotFound
	}
	if isMusicBrainzTransientError(err) {
		return musicBrainzErrorTransient
	}
	return musicBrainzErrorPermanent
}

func artistResolutionErrorOutcome(ctx context.Context, err error, artist *models.Artist) artistResolutionOutcome {
	switch classifyMusicBrainzError(ctx, err) {
	case musicBrainzErrorCanceled:
		return artistResolutionOutcome{}
	case musicBrainzErrorTransient:
		return artistResolutionOutcome{transient: true, retryAfter: artistResolutionRetryAfter(err)}
	default:
		return artistReviewOutcome(artist, models.ArtistResolutionReasonNotFound)
	}
}

func artistResolutionRetryAfter(err error) time.Duration {
	var mbzErr *ports.MusicBrainzError
	if errors.As(err, &mbzErr) && mbzErr.RetryAfter > 0 {
		return mbzErr.RetryAfter
	}
	return 0
}

func isMusicBrainzTransientError(err error) bool {
	return errors.Is(err, ports.ErrMusicBrainzTransient)
}

func contextDone(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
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
