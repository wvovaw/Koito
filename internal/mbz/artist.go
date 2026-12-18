package mbz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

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

const artistAliasFmtStr = "%s/ws/2/artist/%s?inc=aliases"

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

func (c *MusicBrainzClient) GetArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error) {
	mbzArtist := new(MusicBrainzArtist)
	err := c.getEntity(ctx, artistAliasFmtStr, id, mbzArtist)
	if err != nil {
		return nil, fmt.Errorf("GetArtist: %w", err)
	}
	return mbzArtist, nil
}

// SearchArtists ищет артистов по имени. Не более 10 результатов.
func (c *MusicBrainzClient) SearchArtists(ctx context.Context, name string) ([]*MusicBrainzArtist, error) {
	q := url.Values{}
	q.Set("query", `artist:"`+strings.ReplaceAll(name, `"`, "")+`"`)
	q.Set("fmt", "json")
	q.Set("limit", "10")
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/ws/2/artist?%s", c.url, q.Encode()), nil)
	if err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", err)
	}
	body, err := c.queue(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", err)
	}
	var resp struct {
		Artists []*MusicBrainzArtist `json:"artists"`
		Count   int                  `json:"count"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", err)
	}
	return resp.Artists, nil
}
