// Package catalog manages the internal metadata of the catalog of music the user has submitted listens for.
// This includes artists, releases (album, single, ep, etc), and tracks, as well as ingesting
// listens submitted both via the API(s) and other methods.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
)

type GetListensOpts struct {
	ArtistID       int32
	ReleaseGroupID int32
	TrackID        int32
	Limit          int
}

type SaveListenOpts struct {
	TrackID int32
	Time    time.Time
}

type ArtistMbidMap struct {
	Artist string
	Mbid   uuid.UUID
}

// NowPlayingCache records the track a user is currently playing.
type NowPlayingCache interface {
	Set(key string, value interface{}, expiration ...time.Duration)
}

type SubmitListenOpts struct {
	// When true, skips registering the listen and only associates or creates the
	// artist, release, release group, and track in DB
	SkipSaveListen bool

	// When true, skips caching the images and only stores the image url in the db
	SkipCacheImage bool

	MbzCaller          mbz.MusicBrainzCaller
	ImageProvider      images.Provider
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

	UserID           int32
	Client           string
	IsNowPlaying     bool
	NowPlayingCache  NowPlayingCache
	ArtistSeparators []*regexp.Regexp
	ImageCache       *imagecache.Cache
}

func setNowPlaying(opts SubmitListenOpts, trackID int32, duration int32) {
	if opts.NowPlayingCache == nil {
		return
	}
	key := strconv.Itoa(int(opts.UserID))
	if duration == 0 {
		opts.NowPlayingCache.Set(key, trackID)
	} else {
		opts.NowPlayingCache.Set(key, trackID, time.Duration(duration)*time.Second)
	}
}

const (
	ImageSourceUserUpload = "User Upload"
)

type submitListenStore interface {
	db.ArtistStore
	db.AlbumStore
	db.TrackStore
	db.TrackRedirectStore
	db.ListenStore
}

func SubmitListen(ctx context.Context, store submitListenStore, opts SubmitListenOpts) error {
	l := logger.FromContext(ctx)

	if opts.Artist == "" || opts.TrackTitle == "" {
		return errors.New("track name and artist are required")
	}

	// bandaid to ensure new activity does not have sub-second precision
	opts.Time = opts.Time.Truncate(time.Second)

	// Redirect rules are applied before any artist, album, or track is created.
	// A merged or manually redirected source should never recreate its old
	// catalog entries.
	redirect, redirectErr := store.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: redirectArtistNames(opts),
		Title:       opts.TrackTitle,
		Album:       opts.ReleaseTitle,
	})
	if redirectErr != nil && !errors.Is(redirectErr, db.ErrNotFound) {
		l.Err(redirectErr).Msg("Failed to look up track redirect; continuing with normal matching")
	}
	if redirect != nil {
		track, err := store.GetTrack(ctx, db.GetTrackOpts{ID: redirect.TargetTrackID})
		if err != nil {
			l.Err(err).Msg("Track redirect target could not be loaded; continuing with normal matching")
		} else {
			l.Info().Msgf("Redirected listen '%s' by '%s' to track '%s'", opts.TrackTitle, opts.Artist, track.Title)

			if track.Duration == 0 && opts.Duration != 0 {
				if err := store.UpdateTrack(ctx, db.UpdateTrackOpts{
					ID:       track.ID,
					Duration: opts.Duration,
				}); err != nil {
					l.Err(err).Msgf("Failed to update duration for redirected track %s", track.Title)
				}
			}

			if opts.IsNowPlaying {
				setNowPlaying(opts, track.ID, track.Duration)
			}

			if opts.SkipSaveListen {
				return nil
			}

			return store.SaveListen(ctx, db.SaveListenOpts{
				TrackID: track.ID,
				Time:    opts.Time,
				UserID:  opts.UserID,
				Client:  opts.Client,
			})
		}
	}

	artists, err := AssociateArtists(
		ctx,
		store,
		AssociateArtistsOpts{
			ArtistMbzIDs:     opts.ArtistMbzIDs,
			ArtistNames:      opts.ArtistNames,
			ArtistName:       opts.Artist,
			ArtistMbidMap:    opts.ArtistMbidMappings,
			Mbzc:             opts.MbzCaller,
			ImageProvider:    opts.ImageProvider,
			TrackTitle:       opts.TrackTitle,
			SkipCacheImage:   opts.SkipCacheImage,
			ArtistSeparators: opts.ArtistSeparators,
			ImageCache:       opts.ImageCache,
		})
	if err != nil {
		l.Err(err).Msg("Failed to associate artists to listen")
		return fmt.Errorf("SubmitListen: %w", err)
	} else if len(artists) < 1 {
		l.Debug().Msg("Failed to associate any artists to release")
	}

	artistIDs := make([]int32, len(artists))

	for i, artist := range artists {
		artistIDs[i] = artist.ID
		l.Debug().Any("artist", artist).Msg("Matched listen to artist")
	}
	rg, err := AssociateAlbum(ctx, store, AssociateAlbumOpts{
		ReleaseMbzID:      opts.ReleaseMbzID,
		ReleaseGroupMbzID: opts.ReleaseGroupMbzID,
		ReleaseName:       opts.ReleaseTitle,
		TrackName:         opts.TrackTitle,
		Mbzc:              opts.MbzCaller,
		ImageProvider:     opts.ImageProvider,
		Artists:           artists,
		SkipCacheImage:    opts.SkipCacheImage,
		ImageCache:        opts.ImageCache,
	})
	if err != nil {
		l.Error().Err(err).Msg("Failed to associate release group to listen")
		return fmt.Errorf("SubmitListen: %w", err)
	}
	l.Debug().Any("album", rg).Msg("Matched listen to release")

	// ensure artists are associated with release group
	if err := store.AddArtistsToAlbum(ctx, db.AddArtistsToAlbumOpts{
		ArtistIDs: artistIDs,
		AlbumID:   rg.ID,
	}); err != nil {
		l.Error().Err(err).Msg("Failed to associate artists to release group")
		return fmt.Errorf("SubmitListen: %w", err)
	}

	track, err := AssociateTrack(ctx, store, AssociateTrackOpts{
		ArtistIDs:  artistIDs,
		AlbumID:    rg.ID,
		TrackMbzID: opts.RecordingMbzID,
		TrackName:  opts.TrackTitle,
		Duration:   opts.Duration,
		Mbzc:       opts.MbzCaller,
	})
	if err != nil {
		l.Error().Err(err).Msg("Failed to associate track to listen")
		return fmt.Errorf("SubmitListen: %w", err)
	}
	l.Debug().Any("track", track).Msg("Matched listen to track")

	if track.Duration == 0 {
		if opts.Duration != 0 {
			l.Debug().Msg("Updating duration using request information")
			err := store.UpdateTrack(ctx, db.UpdateTrackOpts{
				ID:       track.ID,
				Duration: opts.Duration,
			})
			if err != nil {
				l.Err(err).Msgf("Failed to update duration for track %s", track.Title)
			} else {
				l.Info().Msgf("Duration updated to %d for track '%s'", opts.Duration, track.Title)
			}
		} else if track.MbzID != nil && *track.MbzID != uuid.Nil {
			l.Debug().Msg("Attempting to update duration using MusicBrainz ID")
			mbztrack, err := opts.MbzCaller.GetTrack(ctx, *track.MbzID)
			if err != nil {
				l.Err(err).Msg("Failed to make request to MusicBrainz")
			} else {
				err = store.UpdateTrack(ctx, db.UpdateTrackOpts{
					ID:       track.ID,
					Duration: int32(mbztrack.LengthMs / 1000),
				})
				if err != nil {
					l.Err(err).Msgf("Failed to update duration for track %s", track.Title)
				} else {
					l.Info().Msgf("Duration updated to %d for track '%s'", mbztrack.LengthMs/1000, track.Title)
				}
			}
		}
	}

	if opts.IsNowPlaying {
		setNowPlaying(opts, track.ID, track.Duration)
	}

	if opts.SkipSaveListen {
		return nil
	}

	l.Info().Msgf("Received listen: '%s' by %s, from release '%s'", track.Title, buildArtistStr(artists), rg.Title)

	return store.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID,
		Time:    opts.Time,
		UserID:  opts.UserID,
		Client:  opts.Client,
	})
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

func buildArtistStr(artists []*models.Artist) string {
	artistNames := make([]string, len(artists))
	for i, artist := range artists {
		artistNames[i] = artist.Name
	}
	return strings.Join(artistNames, " & ")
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
