// package mbz provides functions for interacting with the musicbrainz api
package mbz

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/queue"
)

// Type aliases keep internal/mbz source-compatible while the contract and
// MusicBrainz DTOs live in the application ports package.
type (
	MusicBrainzArea         = ports.MusicBrainzArea
	MusicBrainzArtist       = ports.MusicBrainzArtist
	MusicBrainzArtistAlias  = ports.MusicBrainzArtistAlias
	MusicBrainzReleaseGroup = ports.MusicBrainzReleaseGroup
	MusicBrainzRelease      = ports.MusicBrainzRelease
	MusicBrainzArtistCredit = ports.MusicBrainzArtistCredit
	TextRepresentation      = ports.TextRepresentation
	MusicBrainzTrack        = ports.MusicBrainzTrack
	MusicBrainzCaller       = ports.MusicBrainzCaller
)

type MusicBrainzClient struct {
	url          string
	userAgent    string
	requestQueue *queue.RequestQueue
}

type Config struct {
	URL       string
	UserAgent string
	RateLimit int
}

func NewMusicBrainzClient(config Config) *MusicBrainzClient {
	return &MusicBrainzClient{
		url:          config.URL,
		userAgent:    config.UserAgent,
		requestQueue: queue.NewRequestQueue(config.RateLimit, config.RateLimit),
	}
}

func (c *MusicBrainzClient) Shutdown() {
	c.requestQueue.Shutdown()
}

func (c *MusicBrainzClient) getEntity(ctx context.Context, fmtStr string, id uuid.UUID, result any) error {
	l := logger.FromContext(ctx)
	url := fmt.Sprintf(fmtStr, c.url, id.String())
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		l.Err(err).Msg("Failed to build MusicBrainz request")
		return fmt.Errorf("getEntity: %w", err)
	}
	l.Debug().Msg("Adding MusicBrainz request to queue")
	body, err := c.queue(ctx, req)
	if err != nil {
		l.Err(err).Msg("MusicBrainz request failed")
		return fmt.Errorf("getEntity: %w", err)
	}

	err = json.Unmarshal(body, result)
	if err != nil {
		l.Err(err).Str("body", string(body)).Msg("Failed to unmarshal MusicBrainz response body")
		return fmt.Errorf("getEntity: %w", err)
	}

	return nil
}

func (c *MusicBrainzClient) queue(ctx context.Context, req *http.Request) ([]byte, error) {
	l := logger.FromContext(ctx)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resultChan := c.requestQueue.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- queue.RequestResult) {
		jobReq := req.WithContext(ctx)
		resp, err := client.Do(jobReq)
		if err != nil {
			l.Err(err).Str("url", req.URL.String()).Msg("Failed to contact MusicBrainz")
			done <- queue.RequestResult{Err: err}
			return
		}
		if resp == nil {
			done <- queue.RequestResult{Err: fmt.Errorf("mbz: nil response")}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode >= 300 || resp.StatusCode < 200 {
			done <- queue.RequestResult{Err: fmt.Errorf("received non-ok status from MusicBrainz: %s", resp.Status)}
			return
		}

		body, err := io.ReadAll(resp.Body)
		done <- queue.RequestResult{Body: body, Err: err}
	})

	select {
	case result := <-resultChan:
		return result.Body, result.Err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
