package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/gabehf/koito/internal/application/ports"
)

func TestArtistResolutionRetryDelay(t *testing.T) {
	tests := []struct {
		name       string
		backoff    time.Duration
		max        time.Duration
		retryAfter time.Duration
		want       time.Duration
	}{
		{name: "backoff", backoff: 5 * time.Second, max: time.Minute, want: 5 * time.Second},
		{name: "backoff capped", backoff: 2 * time.Minute, max: time.Minute, want: time.Minute},
		{name: "retry after wins", backoff: 5 * time.Second, max: time.Minute, retryAfter: 30 * time.Second, want: 30 * time.Second},
		{name: "backoff wins over smaller retry after", backoff: 5 * time.Second, max: time.Minute, retryAfter: time.Second, want: 5 * time.Second},
		{name: "zero retry after keeps backoff", backoff: 5 * time.Second, max: time.Minute, retryAfter: 0, want: 5 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := artistResolutionRetryDelay(tt.backoff, tt.max, tt.retryAfter)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNextArtistResolutionRetry(t *testing.T) {
	assert.Equal(t, 20*time.Second, nextArtistResolutionRetry(10*time.Second, time.Minute))
	assert.Equal(t, time.Minute, nextArtistResolutionRetry(45*time.Second, time.Minute))
	assert.Equal(t, time.Minute, nextArtistResolutionRetry(time.Minute, time.Minute))
	assert.Equal(t, time.Duration(0), nextArtistResolutionRetry(0, time.Minute))
}

func TestIsMusicBrainzTransientError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "transient sentinel", err: ports.ErrMusicBrainzTransient, want: true},
		{name: "transient typed", err: &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"}, want: true},
		{name: "wrapped transient", err: fmt.Errorf("request: %w", &ports.MusicBrainzError{Transient: true}), want: true},
		{name: "not found", err: &ports.MusicBrainzError{NotFound: true, Status: "404 Not Found"}, want: false},
		{name: "unclassified typed", err: &ports.MusicBrainzError{Status: "403 Forbidden"}, want: false},
		{name: "plain error", err: errors.New("musicbrainz disabled"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isMusicBrainzTransientError(tt.err))
		})
	}
}

func TestClassifyMusicBrainzError(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want musicBrainzErrorKind
	}{
		{name: "canceled context", ctx: canceledCtx, err: &ports.MusicBrainzError{Transient: true}, want: musicBrainzErrorCanceled},
		{name: "not found sentinel", ctx: context.Background(), err: ports.ErrMusicBrainzNotFound, want: musicBrainzErrorNotFound},
		{name: "not found typed", ctx: context.Background(), err: &ports.MusicBrainzError{NotFound: true, Status: "404 Not Found"}, want: musicBrainzErrorNotFound},
		{name: "transient sentinel", ctx: context.Background(), err: ports.ErrMusicBrainzTransient, want: musicBrainzErrorTransient},
		{name: "transient typed", ctx: context.Background(), err: &ports.MusicBrainzError{Transient: true, Status: "503 Service Unavailable"}, want: musicBrainzErrorTransient},
		{name: "unclassified typed", ctx: context.Background(), err: &ports.MusicBrainzError{Status: "403 Forbidden"}, want: musicBrainzErrorPermanent},
		{name: "plain error", ctx: context.Background(), err: errors.New("musicbrainz disabled"), want: musicBrainzErrorPermanent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, classifyMusicBrainzError(tt.ctx, tt.err))
		})
	}
}
