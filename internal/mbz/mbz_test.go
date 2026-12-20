package mbz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewMusicBrainzClientUsesInjectedConfig(t *testing.T) {
	var gotUserAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserAgent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := NewMusicBrainzClient(Config{
		URL:       srv.URL,
		UserAgent: "koito-test/1.0",
		RateLimit: 10,
	})
	defer c.Shutdown()

	require.Equal(t, srv.URL, c.url)
	require.Equal(t, "koito-test/1.0", c.userAgent)

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	artist, err := c.GetArtist(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "Queen", artist.Name)
	require.Equal(t, "koito-test/1.0", gotUserAgent)
}

func TestNewMusicBrainzClientUsesInjectedRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := NewMusicBrainzClient(Config{
		URL:       srv.URL,
		UserAgent: "test",
		RateLimit: 1,
	})
	defer c.Shutdown()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	_, err := c.GetArtist(context.Background(), id)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = c.GetArtist(ctx, id)
	require.Error(t, err)
	require.True(t, errors.Is(err, context.DeadlineExceeded), "unexpected error: %v", err)
}
