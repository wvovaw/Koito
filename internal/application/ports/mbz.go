package ports

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type MusicBrainzArea struct {
	Name           string   `json:"name"`
	Iso3166_1Codes []string `json:"iso-3166-1-codes"`
}

type MusicBrainzArtist struct {
	Name      string                   `json:"name"`
	SortName  string                   `json:"sort_name"`
	Gender    string                   `json:"gender"`
	Type      string                   `json:"type"`
	Country   string                   `json:"country"` // приходит только в результатах поиска
	Area      MusicBrainzArea          `json:"area"`
	BeginArea MusicBrainzArea          `json:"begin-area"`
	Aliases   []MusicBrainzArtistAlias `json:"aliases"`
	Score     int                      `json:"score"`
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

// Коды ISO 3166-1, которые MusicBrainz использует для особых областей, а не
// для стран. Сейчас это только XW = [Worldwide]. XK (Kosovo) остаётся страной.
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

// CountryCode возвращает код страны ISO 3166-1 alpha-2 заглавными буквами или "".
// Порядок: первый элемент area.iso-3166-1-codes, затем первый элемент
// begin-area.iso-3166-1-codes, затем поле Country.
// Значение принимается, только если это ровно две ASCII-латинские буквы и
// код обозначает страну, а не особую область MusicBrainz (XW).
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

// PrimaryAliases возвращает имя артиста первым элементом, затем все aliases
// с Primary == true, без повторов.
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
