package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/rs/zerolog"
	"golang.org/x/sync/singleflight"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type (
	LbzListenType          = lbz.ListenType
	LbzSubmitListenRequest = lbz.SubmitListenRequest
	LbzSubmitListenPayload = lbz.SubmitListenPayload
	LbzTrackMeta           = lbz.TrackMeta
	LbzArtist              = lbz.Artist
	LbzMBIDMapping         = lbz.MBIDMapping
	LbzAdditionalInfo      = lbz.AdditionalInfo
)

const (
	ListenTypeSingle     = lbz.ListenTypeSingle
	ListenTypePlayingNow = lbz.ListenTypePlayingNow
	ListenTypeImport     = lbz.ListenTypeImport
)

const (
	maxListensPerRequest   = 1000
	maxConcurrentLbzRelays = 4

	lbzRelayMaxResponseSize = int64(64 << 10)
)

var sfGroup singleflight.Group

var lbzRelaySem = make(chan struct{}, maxConcurrentLbzRelays)

// ListenBrainz submit responses keep their fixed legacy body shape.
var (
	lbzOKBody       = []byte(`{"status": "ok"}`)
	lbzInternalBody = []byte(`{"status": "internal server error"}`)
)

func validateLbzRequest(req *LbzSubmitListenRequest) string {
	switch req.ListenType {
	case ListenTypeSingle, ListenTypePlayingNow, ListenTypeImport:
	default:
		req.ListenType = ListenTypeSingle
	}
	if len(req.Payload) < 1 {
		return "payload is nil"
	}
	if len(req.Payload) > maxListensPerRequest {
		return "payload exceeds max listens per request"
	}
	if len(req.Payload) != 1 && req.ListenType != ListenTypeImport {
		return "payload must only contain one listen for non-import requests"
	}
	for _, payload := range req.Payload {
		if payload.TrackMeta.ArtistName == "" || payload.TrackMeta.TrackName == "" {
			return "Artist name or track name are missing"
		}
	}
	return ""
}

func LbzSubmitListenHandler(svc *application.CatalogService) func(w http.ResponseWriter, r *http.Request) {
	return middleware.ErrorHandler(func(w http.ResponseWriter, r *http.Request) error {
		l := logger.FromContext(r.Context())

		l.Debug().Msg("LbzSubmitListenHandler: Received request to submit listens")

		var req LbzSubmitListenRequest
		requestBytes, err := io.ReadAll(r.Body)
		if err != nil {
			l.Err(err).Msg("LbzSubmitListenHandler: Failed to read request body")
			return httperr.BadRequest("failed to read request body")
		}

		if err := json.NewDecoder(bytes.NewBuffer(requestBytes)).Decode(&req); err != nil {
			l.Err(err).Msg("LbzSubmitListenHandler: Failed to decode request")
			return httperr.BadRequest("failed to decode request")
		}

		u := middleware.GetUserFromContext(r.Context())
		if u == nil {
			l.Debug().Msg("LbzSubmitListenHandler: Unauthorized request (user context is nil)")
			return httperr.Unauthorized()
		}

		l.Info().Any("request_body", req).Msg("LbzSubmitListenHandler: Parsed request body")

		if msg := validateLbzRequest(&req); msg != "" {
			l.Debug().Str("error", msg).Msg("LbzSubmitListenHandler: Invalid request")
			return httperr.BadRequest(msg)
		}

		for _, payload := range req.Payload {
			opts := application.ToSubmitListenOpts(payload, time.Now(), cfg.ArtistSeparators())
			opts.UserID = u.ID
			opts.IsNowPlaying = req.ListenType == ListenTypePlayingNow
			opts.SkipSaveListen = req.ListenType == ListenTypePlayingNow

			_, err, shared := sfGroup.Do(buildCaolescingKey(payload), func() (interface{}, error) {
				return 0, svc.SubmitListen(r.Context(), opts)
			})
			if shared {
				l.Info().Msg("LbzSubmitListenHandler: Duplicate requests detected; results were coalesced")
			}
			if err != nil {
				l.Err(err).Msg("LbzSubmitListenHandler: Failed to submit listen")
				httperr.WriteJSONBytes(w, http.StatusInternalServerError, lbzInternalBody)
				return nil
			}
		}

		startLbzRelay(requestBytes, l)
		l.Debug().Msg("LbzSubmitListenHandler: Successfully processed listens")
		httperr.WriteJSONBytes(w, http.StatusOK, lbzOKBody)
		return nil
	})
}

func startLbzRelay(requestBytes []byte, l *zerolog.Logger) {
	if !cfg.LbzRelayEnabled() {
		return
	}
	select {
	case lbzRelaySem <- struct{}{}:
		go func() {
			defer func() { <-lbzRelaySem }()
			doLbzRelay(requestBytes, l)
		}()
	default:
		l.Warn().Msg("LbzSubmitListenHandler: Relay concurrency limit reached; skipping relay")
	}
}

func doLbzRelay(requestBytes []byte, l *zerolog.Logger) {
	defer func() {
		if r := recover(); r != nil {
			l.Error().Interface("recover", r).Msg("doLbzRelay: Panic occurred")
		}
	}()
	const (
		maxRetryDuration = 3 * time.Minute
		initialBackoff   = 5 * time.Second
		maxBackoff       = 40 * time.Second
	)
	client := httpclient.New(httpclient.Options{
		Timeout:      30 * time.Second,
		UserAgent:    cfg.UserAgent(),
		MaxBodyBytes: lbzRelayMaxResponseSize,
	})
	doLbzRelayWithClient(context.Background(), requestBytes, l, client, initialBackoff, maxBackoff, maxRetryDuration)
}

func doLbzRelayWithClient(ctx context.Context, requestBytes []byte, l *zerolog.Logger, client *httpclient.Client, initialBackoff, maxBackoff, maxRetryDuration time.Duration) {
	url := cfg.LbzRelayUrl() + "/submit-listens"
	token := cfg.LbzRelayToken()

	start := time.Now()
	backoff := initialBackoff

	for {
		l.Debug().Msg("doLbzRelay: Building ListenBrainz relay request")
		req, err := client.NewRequest(ctx, http.MethodPost, url, bytes.NewReader(requestBytes))
		if err != nil {
			l.Err(err).Msg("doLbzRelay: Failed to build ListenBrainz relay request")
			return
		}
		req.Header.Set("Authorization", "Token "+token)
		req.Header.Set("Content-Type", "application/json")

		l.Debug().Msg("doLbzRelay: Sending ListenBrainz relay request")
		resp, err := client.Do(req)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			l.Err(err).Msg("doLbzRelay: Failed to send ListenBrainz relay request")
			return
		}
		if resp == nil {
			l.Error().Msg("doLbzRelay: Received nil response from ListenBrainz relay")
			return
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			_ = resp.Body.Close()
			l.Info().Msg("doLbzRelay: Successfully relayed ListenBrainz submission")
			return
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, lbzRelayMaxResponseSize))
		_ = resp.Body.Close()

		if resp.StatusCode >= 500 && time.Since(start)+backoff <= maxRetryDuration {
			l.Warn().
				Int("status", resp.StatusCode).
				Str("response", string(body)).
				Msg("doLbzRelay: Retryable server error from ListenBrainz relay, retrying...")
			time.Sleep(backoff)
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		l.Warn().
			Int("status", resp.StatusCode).
			Str("response", string(body)).
			Msg("doLbzRelay: Non-2XX response from ListenBrainz relay")
		return
	}
}

func buildCaolescingKey(p LbzSubmitListenPayload) string {
	// the key not including the listen_type introduces the very rare possibility of a playing_now
	// request taking precedence over a single, meaning that a listen will not be logged when it
	// should, however that would require a playing_now request to fire a few seconds before a 'single'
	// of the same track, which should never happen outside of misbehaving clients
	//
	// this could be fixed by restructuring the database inserts for idempotency, which would
	// eliminate the need to coalesce responses, however i'm not gonna do that right now
	return fmt.Sprintf("%s:%s:%s", p.TrackMeta.ArtistName, p.TrackMeta.TrackName, p.TrackMeta.ReleaseName)
}
