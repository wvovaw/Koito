package mbz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/queue"
)

type (
	MusicBrainzArea         = ports.MusicBrainzArea
	MusicBrainzArtist       = ports.MusicBrainzArtist
	MusicBrainzArtistAlias  = ports.MusicBrainzArtistAlias
	MusicBrainzLifeSpan     = ports.MusicBrainzLifeSpan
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
	URL          string
	UserAgent    string
	RateLimit    int
	Timeout      time.Duration
	MaxBodyBytes int64
}

const (
	defaultTimeout      = 10 * time.Second
	maxResponseBodySize = int64(4 << 20)
)

func NewMusicBrainzClient(config Config) *MusicBrainzClient {
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxBodyBytes := config.MaxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = maxResponseBodySize
	}
	client := httpclient.New(httpclient.Options{
		Timeout:      timeout,
		UserAgent:    config.UserAgent,
		MaxBodyBytes: maxBodyBytes,
	})
	return &MusicBrainzClient{
		url:          config.URL,
		userAgent:    config.UserAgent,
		requestQueue: queue.NewRequestQueueWithClient(config.RateLimit, config.RateLimit, client.HTTPClient()),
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
		return fmt.Errorf("getEntity: %w", &ports.MusicBrainzError{Cause: err})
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
		return fmt.Errorf("getEntity: %w", &ports.MusicBrainzError{Cause: err})
	}

	return nil
}

func newMusicBrainzStatusError(statusCode int, status string, retryAfter time.Duration) *ports.MusicBrainzError {
	err := &ports.MusicBrainzError{Status: status}
	switch {
	case statusCode == http.StatusNotFound || statusCode == http.StatusBadRequest:
		err.NotFound = true
	case statusCode >= 500 || statusCode == http.StatusTooManyRequests || statusCode == http.StatusRequestTimeout:
		err.Transient = true
		err.RetryAfter = retryAfter
	}
	return err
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
			done <- queue.RequestResult{Err: &ports.MusicBrainzError{Transient: true, Cause: err}}
			return
		}
		if resp == nil {
			done <- queue.RequestResult{Err: &ports.MusicBrainzError{Transient: true}}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode >= 300 || resp.StatusCode < 200 {
			retryAfter, _ := httpclient.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now())
			done <- queue.RequestResult{Err: newMusicBrainzStatusError(resp.StatusCode, resp.Status, retryAfter)}
			return
		}

		body, err := httpclient.ReadLimited(resp.Body, maxResponseBodySize)
		if err != nil {
			mbzErr := &ports.MusicBrainzError{Cause: err}
			if !errors.Is(err, httpclient.ErrResponseTooLarge) {
				mbzErr.Transient = true
			}
			done <- queue.RequestResult{Err: mbzErr}
			return
		}
		done <- queue.RequestResult{Body: body}
	})

	select {
	case result := <-resultChan:
		return result.Body, result.Err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
