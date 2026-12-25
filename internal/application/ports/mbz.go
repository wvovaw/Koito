package ports

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MusicBrainzArea struct {
	Name           string   `json:"name"`
	Iso3166_1Codes []string `json:"iso-3166-1-codes"`
}

type MusicBrainzLifeSpan struct {
	Begin string `json:"begin"`
	End   string `json:"end"`
	Ended bool   `json:"ended"`
}

type MusicBrainzArtist struct {
	ID             string                   `json:"id"`
	Name           string                   `json:"name"`
	SortName       string                   `json:"sort_name"`
	Disambiguation string                   `json:"disambiguation"`
	LifeSpan       MusicBrainzLifeSpan      `json:"life-span"`
	Gender         string                   `json:"gender"`
	Type           string                   `json:"type"`
	Country        string                   `json:"country"`
	Area           MusicBrainzArea          `json:"area"`
	BeginArea      MusicBrainzArea          `json:"begin-area"`
	Aliases        []MusicBrainzArtistAlias `json:"aliases"`
	Score          int                      `json:"score"`
}

var (
	ErrMusicBrainzNotFound  = errors.New("musicbrainz not found")
	ErrMusicBrainzTransient = errors.New("musicbrainz transient error")
)

type MusicBrainzError struct {
	Status     string
	RetryAfter time.Duration
	Transient  bool
	NotFound   bool
	Cause      error
}

func (e *MusicBrainzError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("musicbrainz request failed: %v", e.Cause)
	}
	if e.Status == "" {
		return "musicbrainz request failed"
	}
	if e.RetryAfter > 0 {
		return fmt.Sprintf("received non-ok status from MusicBrainz: %s (retry after %s)", e.Status, e.RetryAfter)
	}
	return fmt.Sprintf("received non-ok status from MusicBrainz: %s", e.Status)
}

func (e *MusicBrainzError) Unwrap() []error {
	errs := make([]error, 0, 3)
	if e.NotFound {
		errs = append(errs, ErrMusicBrainzNotFound)
	}
	if e.Transient {
		errs = append(errs, ErrMusicBrainzTransient)
	}
	if e.Cause != nil {
		errs = append(errs, e.Cause)
	}
	return errs
}

type MusicBrainzArtistAlias struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Primary bool   `json:"primary"`
}

type MusicBrainzReleaseGroup struct {
	Title        string                    `json:"title"`
	Type         string                    `json:"primary_type"`
	ArtistCredit []MusicBrainzArtistCredit `json:"artist-credit"`
	Releases     []MusicBrainzRelease      `json:"releases"`
}

type MusicBrainzRelease struct {
	Title              string                    `json:"title"`
	ID                 string                    `json:"id"`
	ArtistCredit       []MusicBrainzArtistCredit `json:"artist-credit"`
	Status             string                    `json:"status"`
	TextRepresentation TextRepresentation        `json:"text-representation"`
}

type MusicBrainzArtistCredit struct {
	Artist MusicBrainzArtist `json:"artist"`
	Name   string            `json:"name"`
}

type TextRepresentation struct {
	Language string `json:"language"`
	Script   string `json:"script"`
}

type MusicBrainzTrack struct {
	Title    string `json:"title"`
	LengthMs int    `json:"length"`
}

type MusicBrainzCaller interface {
	GetArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error)
	SearchArtists(ctx context.Context, name string) ([]*MusicBrainzArtist, error)
	GetReleaseTitles(ctx context.Context, RGID uuid.UUID) ([]string, error)
	GetTrack(ctx context.Context, id uuid.UUID) (*MusicBrainzTrack, error)
	GetReleaseGroup(ctx context.Context, id uuid.UUID) (*MusicBrainzReleaseGroup, error)
	GetRelease(ctx context.Context, id uuid.UUID) (*MusicBrainzRelease, error)
	Shutdown()
}

var nonCountryAreaCodes = map[string]bool{"XW": true}

func (a *MusicBrainzArtist) normalizeCountryCode(code string) string {
	if len(code) != 2 {
		return ""
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return ""
		}
	}
	upper := strings.ToUpper(code)
	if nonCountryAreaCodes[upper] {
		return ""
	}
	return upper
}

func (a *MusicBrainzArtist) CountryCode() string {
	if a == nil {
		return ""
	}
	candidates := []string{a.Country}
	if len(a.Area.Iso3166_1Codes) > 0 {
		candidates = append([]string{a.Area.Iso3166_1Codes[0]}, candidates...)
	}
	if len(a.BeginArea.Iso3166_1Codes) > 0 {
		candidates = append([]string{a.BeginArea.Iso3166_1Codes[0]}, candidates...)
	}
	for _, code := range candidates {
		if c := a.normalizeCountryCode(code); c != "" {
			return c
		}
	}
	return ""
}

func (a *MusicBrainzArtist) PrimaryAliases() []string {
	ret := []string{a.Name}
	used := map[string]bool{a.Name: true}
	for _, alias := range a.Aliases {
		if alias.Primary && !used[alias.Name] {
			used[alias.Name] = true
			ret = append(ret, alias.Name)
		}
	}
	return ret
}
