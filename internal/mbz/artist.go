package mbz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
)

const artistAliasFmtStr = "%s/ws/2/artist/%s?inc=aliases"

func (c *MusicBrainzClient) GetArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error) {
	mbzArtist := new(MusicBrainzArtist)
	err := c.getEntity(ctx, artistAliasFmtStr, id, mbzArtist)
	if err != nil {
		return nil, fmt.Errorf("GetArtist: %w", err)
	}
	return mbzArtist, nil
}

func (c *MusicBrainzClient) SearchArtists(ctx context.Context, name string) ([]*MusicBrainzArtist, error) {
	q := url.Values{}
	q.Set("query", `artist:"`+strings.ReplaceAll(name, `"`, "")+`"`)
	q.Set("fmt", "json")
	q.Set("limit", "10")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/ws/2/artist?%s", c.url, q.Encode()), nil)
	if err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", &ports.MusicBrainzError{Cause: err})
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
		return nil, fmt.Errorf("SearchArtists: %w", &ports.MusicBrainzError{Cause: err})
	}
	return resp.Artists, nil
}
