package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
)

type ArtistMbidMap struct {
	Artist string
	Mbid   uuid.UUID
}

type SubmitListenOpts struct {
	// When true, skips registering the listen and only associates or creates the
	// artist, release, release group, and track in DB
	SkipSaveListen bool

	// When true, skips caching the images and only stores the image url in the db
	SkipCacheImage bool

	ArtistNames        []string
	Artist             string
	ArtistMbzIDs       []uuid.UUID
	ArtistMbidMappings []ArtistMbidMap
	TrackTitle         string
	RecordingMbzID     uuid.UUID
	Duration           int32 // in seconds
	ReleaseTitle       string
	ReleaseMbzID       uuid.UUID
	ReleaseGroupMbzID  uuid.UUID
	Time               time.Time

	// UserID is the listen owner. Authenticated requests pass the current user
	// and background imports use models.SingleUserID (Koito is single-user).
	UserID           int32
	Client           string
	IsNowPlaying     bool
	ArtistSeparators []*regexp.Regexp
}

func (s *CatalogService) setNowPlaying(opts SubmitListenOpts, trackID int32, duration int32) {
	if s.Cache == nil {
		return
	}
	key := nowPlayingCacheKey()
	if duration == 0 {
		s.Cache.Set(key, trackID)
	} else {
		s.Cache.Set(key, trackID, time.Duration(duration)*time.Second)
	}
}

func (s *CatalogService) SubmitListen(ctx context.Context, opts SubmitListenOpts) error {
	return withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		return s.submitListen(ctx, opts)
	})
}

func (s *CatalogService) submitListen(ctx context.Context, opts SubmitListenOpts) error {
	if opts.Artist == "" || opts.TrackTitle == "" {
		return errors.New("track name and artist are required")
	}

	// bandaid to ensure new activity does not have sub-second precision
	opts.Time = opts.Time.Truncate(time.Second)

	// Redirect rules are applied before any artist, album, or track is created.
	// A merged or manually redirected source should never recreate its old
	// catalog entries.
	redirect, _ := s.Repository.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: redirectArtistNames(opts),
		Title:       opts.TrackTitle,
		Album:       opts.ReleaseTitle,
	})
	if redirect != nil {
		track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{ID: redirect.TargetTrackID})
		if err == nil {
			if track.Duration == 0 && opts.Duration != 0 {
				_ = s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
					ID:       track.ID,
					Duration: opts.Duration,
				})
			}

			if opts.IsNowPlaying {
				s.setNowPlaying(opts, track.ID, track.Duration)
			}

			if opts.SkipSaveListen {
				return nil
			}

			return s.SaveListen(ctx, track.ID, opts.Time, opts.UserID, opts.Client)
		}
	}

	artists, err := s.AssociateArtists(ctx, AssociateArtistsOpts{
		ArtistMbzIDs:     opts.ArtistMbzIDs,
		ArtistNames:      opts.ArtistNames,
		ArtistName:       opts.Artist,
		ArtistMbidMap:    opts.ArtistMbidMappings,
		TrackTitle:       opts.TrackTitle,
		SkipCacheImage:   opts.SkipCacheImage,
		ArtistSeparators: opts.ArtistSeparators,
	})
	if err != nil {
		return fmt.Errorf("SubmitListen: %w", err)
	}

	artistIDs := make([]int32, len(artists))
	for i, artist := range artists {
		artistIDs[i] = artist.ID
	}

	rg, err := s.AssociateAlbum(ctx, AssociateAlbumOpts{
		ReleaseMbzID:      opts.ReleaseMbzID,
		ReleaseGroupMbzID: opts.ReleaseGroupMbzID,
		ReleaseName:       opts.ReleaseTitle,
		TrackName:         opts.TrackTitle,
		Artists:           artists,
		SkipCacheImage:    opts.SkipCacheImage,
	})
	if err != nil {
		return fmt.Errorf("SubmitListen: %w", err)
	}

	// ensure artists are associated with release group
	if err := s.Repository.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{
		ArtistIDs: artistIDs,
		AlbumID:   rg.ID,
	}); err != nil {
		return fmt.Errorf("SubmitListen: %w", err)
	}

	track, err := s.AssociateTrack(ctx, AssociateTrackOpts{
		ArtistIDs:  artistIDs,
		AlbumID:    rg.ID,
		TrackMbzID: opts.RecordingMbzID,
		TrackName:  opts.TrackTitle,
		Duration:   opts.Duration,
	})
	if err != nil {
		return fmt.Errorf("SubmitListen: %w", err)
	}

	if track.Duration == 0 {
		if opts.Duration != 0 {
			_ = s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
				ID:       track.ID,
				Duration: opts.Duration,
			})
		} else if track.MbzID != nil && *track.MbzID != uuid.Nil && s.MusicBrainz != nil {
			mbztrack, err := s.MusicBrainz.GetTrack(ctx, *track.MbzID)
			if err == nil {
				_ = s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
					ID:       track.ID,
					Duration: int32(mbztrack.LengthMs / 1000),
				})
			}
		}
	}

	if opts.IsNowPlaying {
		s.setNowPlaying(opts, track.ID, track.Duration)
	}

	if opts.SkipSaveListen {
		return nil
	}

	return s.SaveListen(ctx, track.ID, opts.Time, opts.UserID, opts.Client)
}

func redirectArtistNames(opts SubmitListenOpts) []string {
	names := make([]string, 0, 2+len(opts.ArtistNames)+len(opts.ArtistMbidMappings))
	names = append(names, opts.Artist)
	names = append(names, opts.ArtistNames...)
	for _, mapping := range opts.ArtistMbidMappings {
		names = append(names, mapping.Artist)
	}
	names = append(names, ParseArtists(opts.Artist, opts.TrackTitle, resolveArtistSeparators(opts.ArtistSeparators))...)
	return names
}

var (
	// Bracketed feat patterns
	bracketFeatPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\([fF]eat\. ([^)]*)\)`),
		regexp.MustCompile(`(?i)\[[fF]eat\. ([^\]]*)\]`),
	}
	// Inline feat (not in brackets)
	inlineFeatPattern = regexp.MustCompile(`(?i)[fF]eat\. ([^()\[\]]+)$`)

	// Delimiters only used inside feat. sections
	featSplitDelimiters = regexp.MustCompile(`(?i)\s*(?:,|&|and|·)\s*`)
)

var defaultArtistSeparators = []*regexp.Regexp{regexp.MustCompile(`\s+·\s+`)}

func resolveArtistSeparators(separators []*regexp.Regexp) []*regexp.Regexp {
	if len(separators) == 0 {
		return defaultArtistSeparators
	}
	return separators
}

// ParseArtists extracts all contributing artist names from the artist and title strings
func ParseArtists(artist string, title string, addlSeparators []*regexp.Regexp) []string {
	seen := make(map[string]struct{})
	var out []string

	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, exists := seen[name]; !exists {
			seen[name] = struct{}{}
			out = append(out, name)
		}
	}

	// Extract bracketed features from artist
	for _, re := range bracketFeatPatterns {
		if matches := re.FindStringSubmatch(artist); matches != nil {
			artist = strings.Replace(artist, matches[0], "", 1)
			for _, name := range featSplitDelimiters.Split(matches[1], -1) {
				add(name)
			}
		}
	}
	// Extract inline feat. from artist
	if matches := inlineFeatPattern.FindStringSubmatch(artist); matches != nil {
		artist = strings.Replace(artist, matches[0], "", 1)
		for _, name := range featSplitDelimiters.Split(matches[1], -1) {
			add(name)
		}
	}

	// Add base artist(s)
	l1 := len(out)
	for _, re := range addlSeparators {
		for _, name := range re.Split(artist, -1) {
			if name == artist {
				continue
			}
			add(name)
		}
	}
	// Only add the full artist string if no splitters were matched
	if l1 == len(out) {
		add(artist)
	}

	// Extract features from title
	for _, re := range bracketFeatPatterns {
		if matches := re.FindStringSubmatch(title); matches != nil {
			for _, name := range featSplitDelimiters.Split(matches[1], -1) {
				add(name)
			}
		}
	}
	if matches := inlineFeatPattern.FindStringSubmatch(title); matches != nil {
		for _, name := range featSplitDelimiters.Split(matches[1], -1) {
			add(name)
		}
	}

	return out
}
