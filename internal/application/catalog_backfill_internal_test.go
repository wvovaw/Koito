package application

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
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
