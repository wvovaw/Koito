package mbz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/queue"
)

func newTestMBZClient(t *testing.T, serverURL string, rateLimit int) *MusicBrainzClient {
	t.Helper()
	c := NewMusicBrainzClient(Config{
		URL:       serverURL,
		UserAgent: "koito-test/1.0",
		RateLimit: rateLimit,
	})
	t.Cleanup(c.Shutdown)
	return c
}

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

func TestNewMusicBrainzClientNonPositiveRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	for _, limit := range []int{0, -1} {
		t.Run(fmt.Sprintf("rate_%d", limit), func(t *testing.T) {
			c := newTestMBZClient(t, srv.URL, limit)
			artist, err := c.GetArtist(context.Background(), id)
			require.NoError(t, err)
			require.Equal(t, "Queen", artist.Name)
		})
	}
}

func TestMusicBrainzClientSendsHeaders(t *testing.T) {
	type requestInfo struct {
		method string
		agent  string
		accept string
	}
	requests := make(chan requestInfo, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- requestInfo{
			method: r.Method,
			agent:  r.Header.Get("User-Agent"),
			accept: r.Header.Get("Accept"),
		}
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	artist, err := c.GetArtist(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "Queen", artist.Name)

	info := <-requests
	require.Equal(t, http.MethodGet, info.method)
	require.Equal(t, "koito-test/1.0", info.agent)
	require.Equal(t, "application/json", info.accept)
}

func TestMusicBrainzClientHTTPStatusErrors(t *testing.T) {
	tests := []struct {
		name          string
		status        int
		wantNotFound  bool
		wantTransient bool
	}{
		{name: "bad request", status: http.StatusBadRequest, wantNotFound: true},
		{name: "not found", status: http.StatusNotFound, wantNotFound: true},
		{name: "forbidden", status: http.StatusForbidden},
		{name: "request timeout", status: http.StatusRequestTimeout, wantTransient: true},
		{name: "too many requests", status: http.StatusTooManyRequests, wantTransient: true},
		{name: "server error", status: http.StatusInternalServerError, wantTransient: true},
		{name: "unavailable", status: http.StatusServiceUnavailable, wantTransient: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte("upstream error"))
			}))
			defer srv.Close()

			c := newTestMBZClient(t, srv.URL, 10)
			id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
			artist, err := c.GetArtist(context.Background(), id)
			require.Nil(t, artist)
			require.ErrorContains(t, err, "GetArtist")
			require.ErrorContains(t, err, "non-ok status")
			require.Equal(t, tt.wantNotFound, errors.Is(err, ports.ErrMusicBrainzNotFound))
			require.Equal(t, tt.wantTransient, errors.Is(err, ports.ErrMusicBrainzTransient))
			require.Equal(t, int32(1), requests.Load(), "non-2xx must not be retried")
		})
	}
}

func TestMusicBrainzClientMalformedJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty", body: ""},
		{name: "truncated", body: `{"name":`},
		{name: "wrong type", body: `{"name":123}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			c := newTestMBZClient(t, srv.URL, 10)
			id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
			artist, err := c.GetArtist(context.Background(), id)
			require.Nil(t, artist)
			require.ErrorContains(t, err, "GetArtist")
			require.False(t, errors.Is(err, ports.ErrMusicBrainzTransient))
		})
	}
}

func TestMusicBrainzClientNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()

	c := newTestMBZClient(t, url, 10)
	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	_, err := c.GetArtist(context.Background(), id)
	require.Error(t, err)
	require.ErrorContains(t, err, "GetArtist")
	require.ErrorIs(t, err, ports.ErrMusicBrainzTransient)
}

func TestMusicBrainzClientInvalidURL(t *testing.T) {
	c := newTestMBZClient(t, "://invalid", 10)
	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")

	_, err := c.GetArtist(context.Background(), id)
	require.ErrorContains(t, err, "GetArtist")

	_, err = c.SearchArtists(context.Background(), "Queen")
	require.ErrorContains(t, err, "SearchArtists")
}

func TestMusicBrainzClientCanceledContextSkipsRequest(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	_, err := c.GetArtist(ctx, id)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, requests.Load())
}

func TestMusicBrainzClientContextDeadlineDuringRequest(t *testing.T) {
	handlerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(handlerDone)
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	start := time.Now()
	_, err := c.GetArtist(ctx, id)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 2*time.Second)

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not observe request cancellation")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type closeTrackingBody struct {
	io.Reader
	closed atomic.Bool
}

func (b *closeTrackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestMusicBrainzClientClosesResponseBody(t *testing.T) {
	originalTransport := http.DefaultTransport
	t.Cleanup(func() {
		http.DefaultTransport = originalTransport
	})

	tests := []struct {
		name    string
		status  int
		body    func() io.Reader
		wantErr bool
	}{
		{
			name:   "success",
			status: http.StatusOK,
			body:   func() io.Reader { return strings.NewReader(queenFixture) },
		},
		{
			name:    "non-ok status",
			status:  http.StatusServiceUnavailable,
			body:    func() io.Reader { return strings.NewReader("unavailable") },
			wantErr: true,
		},
		{
			name:    "read error",
			status:  http.StatusOK,
			body:    func() io.Reader { return failingReader{} },
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &closeTrackingBody{Reader: tt.body()}
			http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: tt.status,
					Status:     fmt.Sprintf("%d %s", tt.status, http.StatusText(tt.status)),
					Header:     make(http.Header),
					Body:       body,
					Request:    r,
				}, nil
			})

			c := newTestMBZClient(t, "http://mbz.test", 10)
			id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
			_, err := c.GetArtist(context.Background(), id)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			c.Shutdown()
			require.True(t, body.closed.Load(), "response body must be closed")
		})
	}
}

func TestMusicBrainzClientShutdownWaitsForInFlightAndRejectsNew(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() {
		releaseOnce.Do(func() { close(release) })
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()
	defer releaseFn()

	c := NewMusicBrainzClient(Config{
		URL:       srv.URL,
		UserAgent: "test",
		RateLimit: 10,
	})
	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")

	errCh := make(chan error, 1)
	go func() {
		_, err := c.GetArtist(context.Background(), id)
		errCh <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request did not start")
	}

	shutdownDone := make(chan struct{})
	go func() {
		c.Shutdown()
		close(shutdownDone)
	}()
	select {
	case <-shutdownDone:
		t.Fatal("Shutdown returned before in-flight request finished")
	case <-time.After(50 * time.Millisecond):
	}

	releaseFn()
	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight request did not finish")
	}
	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return")
	}

	_, err := c.GetArtist(context.Background(), id)
	require.ErrorIs(t, err, queue.ErrQueueClosed)
	require.NotPanics(t, func() { c.Shutdown() })
}

func TestMusicBrainzClientConcurrentRequests(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/ws/2/artist" {
			_, _ = w.Write([]byte(`{"artists":[{"name":"Queen"}],"count":1}`))
			return
		}
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 1000)
	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	const workers = 16
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				artist, err := c.GetArtist(context.Background(), id)
				if err != nil {
					errCh <- err
					return
				}
				if artist.Name != "Queen" {
					errCh <- fmt.Errorf("unexpected artist name %q", artist.Name)
				}
				return
			}
			artists, err := c.SearchArtists(context.Background(), "Queen")
			if err != nil {
				errCh <- err
				return
			}
			if len(artists) != 1 || artists[0].Name != "Queen" {
				errCh <- fmt.Errorf("unexpected search result: %+v", artists)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	require.Equal(t, int32(workers), requests.Load())
}

func TestMusicBrainzClientResponseBodyLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := NewMusicBrainzClient(Config{
		URL:          srv.URL,
		UserAgent:    "test",
		RateLimit:    10,
		MaxBodyBytes: 16,
	})
	defer c.Shutdown()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	_, err := c.GetArtist(context.Background(), id)
	require.ErrorContains(t, err, "exceeds")
}
