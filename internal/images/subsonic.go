package images

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/queue"
)

type SubsonicClient struct {
	url          string
	userAgent    string
	authParams   string
	requestQueue *queue.RequestQueue
}

type SubsonicAlbumResponse struct {
	SubsonicResponse struct {
		Status        string `json:"status"`
		SearchResult3 struct {
			Album []struct {
				CoverArt string `json:"coverArt"`
				Artist   string `json:"artist"`
				MBID     string `json:"musicBrainzId"`
			} `json:"album"`
		} `json:"searchResult3"`
	} `json:"subsonic-response"`
}

type SubsonicArtistResponse struct {
	SubsonicResponse struct {
		Status        string `json:"status"`
		SearchResult3 struct {
			Artist []struct {
				ArtistImageUrl string `json:"artistImageUrl"`
			} `json:"artist"`
		} `json:"searchResult3"`
	} `json:"subsonic-response"`
}

const (
	subsonicAlbumSearchFmtStr  = "/rest/search3?%s&f=json&query=%s&v=1.13.0&c=koito&artistCount=0&songCount=0&albumCount=10"
	subsonicArtistSearchFmtStr = "/rest/search3?%s&f=json&query=%s&v=1.13.0&c=koito&artistCount=1&songCount=0&albumCount=0"
	subsonicCoverArtFmtStr     = "/rest/getCoverArt?%s&id=%s&v=1.13.0&c=koito"
)

func NewSubsonicClient(url, authParams, userAgent string) *SubsonicClient {
	return &SubsonicClient{
		url:          url,
		userAgent:    userAgent,
		authParams:   authParams,
		requestQueue: newProviderQueue(userAgent),
	}
}

func (c *SubsonicClient) Shutdown() {
	if c != nil && c.requestQueue != nil {
		c.requestQueue.Shutdown()
	}
}

func (c *SubsonicClient) queue(ctx context.Context, req *http.Request) ([]byte, error) {
	l := logger.FromContext(ctx)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resultChan := c.requestQueue.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- queue.RequestResult) {
		jobReq := req.WithContext(ctx)
		resp, err := client.Do(jobReq)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			l.Debug().Err(err).Str("url", req.URL.String()).Msg("Failed to contact ImageSrc")
			done <- queue.RequestResult{Err: err}
			return
		}
		if resp == nil {
			done <- queue.RequestResult{Err: fmt.Errorf("subsonic: nil response")}
			return
		}
		if resp.Body == nil {
			done <- queue.RequestResult{Err: fmt.Errorf("subsonic: nil response body")}
			return
		}
		if resp.StatusCode >= 300 || resp.StatusCode < 200 {
			_ = resp.Body.Close()
			done <- queue.RequestResult{Err: fmt.Errorf("received non-ok status from Subsonic: %s", resp.Status)}
			return
		}

		body, err := readLimited(resp.Body, maxProviderResponseBytes)
		_ = resp.Body.Close()
		done <- queue.RequestResult{Body: body, Err: err}
	})

	select {
	case result := <-resultChan:
		return result.Body, result.Err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *SubsonicClient) getEntity(ctx context.Context, endpoint string, result any) error {
	l := logger.FromContext(ctx)
	url := c.url + endpoint
	l.Debug().Msgf("Sending request to ImageSrc: GET %s", url)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fmt.Errorf("getEntity: %w", err)
	}
	l.Debug().Msg("Adding ImageSrc request to queue")
	body, err := c.queue(ctx, req)
	if err != nil {
		l.Err(err).Msg("Subsonic request failed")
		return fmt.Errorf("getEntity: %w", err)
	}

	err = json.Unmarshal(body, result)
	if err != nil {
		l.Err(err).Msg("Failed to unmarshal Subsonic response")
		return fmt.Errorf("getEntity: %w", err)
	}

	return nil
}

func (c *SubsonicClient) GetAlbumImage(ctx context.Context, mbid *uuid.UUID, artist, album string) (string, error) {
	l := logger.FromContext(ctx)
	resp := new(SubsonicAlbumResponse)
	l.Debug().Msgf("Finding album image for %s from artist %s", album, artist)
	// first try mbid search
	if mbid != nil {
		l.Debug().Str("mbid", mbid.String()).Msg("Searching album image by MBID")
		err := c.getEntity(ctx, fmt.Sprintf(subsonicAlbumSearchFmtStr, c.authParams, url.QueryEscape(mbid.String())), resp)
		if err != nil {
			return "", fmt.Errorf("GetAlbumImage: %w", err)
		}
		l.Debug().Any("subsonic_response", resp).Msg("")
		if len(resp.SubsonicResponse.SearchResult3.Album) >= 1 && resp.SubsonicResponse.SearchResult3.Album[0].CoverArt != "" {
			return c.url + fmt.Sprintf(subsonicCoverArtFmtStr, c.authParams, url.QueryEscape(resp.SubsonicResponse.SearchResult3.Album[0].CoverArt)), nil
		}
	}
	// else do artist match
	l.Debug().Str("title", album).Str("artist", artist).Msg("Searching album image by title and artist")
	resp = new(SubsonicAlbumResponse)
	err := c.getEntity(ctx, fmt.Sprintf(subsonicAlbumSearchFmtStr, c.authParams, url.QueryEscape(album)), resp)
	if err != nil {
		return "", fmt.Errorf("GetAlbumImage: %w", err)
	}
	l.Debug().Any("subsonic_response", resp).Msg("")
	if len(resp.SubsonicResponse.SearchResult3.Album) < 1 {
		return "", fmt.Errorf("GetAlbumImage: failed to get album art from subsonic")
	}
	for _, album := range resp.SubsonicResponse.SearchResult3.Album {
		if album.Artist == artist && album.CoverArt != "" {
			return c.url + fmt.Sprintf(subsonicCoverArtFmtStr, c.authParams, url.QueryEscape(album.CoverArt)), nil
		}
	}
	return "", fmt.Errorf("GetAlbumImage: failed to get album art from subsonic")
}

func (c *SubsonicClient) GetArtistImage(ctx context.Context, mbid *uuid.UUID, artist string) (string, error) {
	l := logger.FromContext(ctx)
	resp := new(SubsonicArtistResponse)
	l.Debug().Msgf("Finding artist image for %s", artist)
	// first try mbid search
	if mbid != nil {
		l.Debug().Str("mbid", mbid.String()).Msg("Searching artist image by MBID")
		err := c.getEntity(ctx, fmt.Sprintf(subsonicArtistSearchFmtStr, c.authParams, url.QueryEscape(mbid.String())), resp)
		if err != nil {
			return "", fmt.Errorf("GetArtistImage: %w", err)
		}
		l.Debug().Any("subsonic_response", resp).Msg("")
		if len(resp.SubsonicResponse.SearchResult3.Artist) < 1 || resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl == "" {
			return "", fmt.Errorf("GetArtistImage: failed to get artist art")
		}
		// Subsonic seems to have a tendency to return an artist image even though the url is a 404
		if err = validateImageURL(ctx, resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl); err != nil {
			return "", fmt.Errorf("GetArtistImage: failed to get validate image url")
		}
		return resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl, nil
	}
	l.Debug().Str("artist", artist).Msg("Searching artist image by name")
	resp = new(SubsonicArtistResponse)
	err := c.getEntity(ctx, fmt.Sprintf(subsonicArtistSearchFmtStr, c.authParams, url.QueryEscape(artist)), resp)
	if err != nil {
		return "", fmt.Errorf("GetArtistImage: %w", err)
	}
	l.Debug().Any("subsonic_response", resp).Msg("")
	if len(resp.SubsonicResponse.SearchResult3.Artist) < 1 || resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl == "" {
		return "", fmt.Errorf("GetArtistImage: failed to get artist art")
	}
	// Subsonic seems to have a tendency to return an artist image even though the url is a 404
	if err = validateImageURL(ctx, resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl); err != nil {
		return "", fmt.Errorf("GetArtistImage: failed to get validate image url")
	}
	return resp.SubsonicResponse.SearchResult3.Artist[0].ArtistImageUrl, nil
}
