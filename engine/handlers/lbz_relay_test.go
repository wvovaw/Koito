package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/httpclient"
)

type relayTestRoundTripper func(*http.Request) (*http.Response, error)

func (f relayTestRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type trackingRelayBody struct {
	*bytes.Reader
	closed atomic.Bool
}

func (b *trackingRelayBody) Close() error {
	b.closed.Store(true)
	return nil
}

func newTrackingRelayBody(s string) *trackingRelayBody {
	return &trackingRelayBody{Reader: bytes.NewReader([]byte(s))}
}

func relayTestLogger() *zerolog.Logger {
	l := zerolog.Nop()
	return &l
}

func relayTestResponse(r *http.Request, status int, body string) (*http.Response, *trackingRelayBody) {
	rb := newTrackingRelayBody(body)
	return &http.Response{
		StatusCode:    status,
		Status:        http.StatusText(status),
		ContentLength: int64(len(body)),
		Body:          rb,
		Header:        make(http.Header),
		Request:       r,
	}, rb
}

func TestLbzRelaySuccess(t *testing.T) {
	var (
		mu             sync.Mutex
		gotMethod      string
		gotPath        string
		gotAuth        string
		gotContentType string
		gotBody        string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		gotBody = string(b)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	useLbzRelay(t, true, srv.URL, "relay-token")

	body := []byte(`{"listen_type":"single","payload":[{"track_metadata":{"artist_name":"A","track_name":"T"}}]}`)
	client := httpclient.New(httpclient.Options{
		Timeout:   time.Second,
		UserAgent: "koito-relay-test",
		Transport: srv.Client().Transport,
	})
	doLbzRelayWithClient(t.Context(), body, relayTestLogger(), client, time.Millisecond, 2*time.Millisecond, time.Second)

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, http.MethodPost, gotMethod)
	require.Equal(t, "/submit-listens", gotPath)
	require.Equal(t, "Token relay-token", gotAuth)
	require.Equal(t, "application/json", gotContentType)
	require.Equal(t, string(body), gotBody)
}

func TestLbzRelayRetriesWithFreshRequestAndClosesBodies(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	body := []byte(`{"listen_type":"single","payload":[{"track_metadata":{"artist_name":"A","track_name":"T"}}]}`)
	var (
		mu              sync.Mutex
		gotBodies       [][]byte
		gotAuth         []string
		gotContentTypes []string
		gotPaths        []string
		gotMethods      []string
		responseBodies  []*trackingRelayBody
		attempts        int
	)
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			reqBody, err := io.ReadAll(r.Body)
			require.NoError(t, err)

			mu.Lock()
			attempts++
			current := attempts
			gotBodies = append(gotBodies, reqBody)
			gotAuth = append(gotAuth, r.Header.Get("Authorization"))
			gotContentTypes = append(gotContentTypes, r.Header.Get("Content-Type"))
			gotPaths = append(gotPaths, r.URL.Path)
			gotMethods = append(gotMethods, r.Method)
			mu.Unlock()

			status := http.StatusInternalServerError
			if current > 1 {
				status = http.StatusOK
			}
			resp, rb := relayTestResponse(r, status, "relay response")
			mu.Lock()
			responseBodies = append(responseBodies, rb)
			mu.Unlock()
			return resp, nil
		}),
	})

	doLbzRelayWithClient(t.Context(), body, relayTestLogger(), client, time.Millisecond, 2*time.Millisecond, time.Second)

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, 2, attempts)
	for i := range gotBodies {
		require.Equal(t, body, gotBodies[i], "attempt %d body", i+1)
		require.Equal(t, "Token relay-token", gotAuth[i], "attempt %d auth", i+1)
		require.Equal(t, "application/json", gotContentTypes[i], "attempt %d content type", i+1)
		require.Equal(t, "/submit-listens", gotPaths[i], "attempt %d path", i+1)
		require.Equal(t, http.MethodPost, gotMethods[i], "attempt %d method", i+1)
	}
	for i, rb := range responseBodies {
		require.True(t, rb.closed.Load(), "response body %d was not closed", i+1)
	}
}

func TestLbzRelayDoesNotRetryNon5xx(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	var (
		attempts int
		closed   []*trackingRelayBody
	)
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			attempts++
			resp, rb := relayTestResponse(r, http.StatusBadRequest, "bad request")
			closed = append(closed, rb)
			return resp, nil
		}),
	})

	doLbzRelayWithClient(t.Context(), []byte(`{"payload":[]}`), relayTestLogger(), client, time.Millisecond, 2*time.Millisecond, time.Second)

	require.Equal(t, 1, attempts)
	require.Len(t, closed, 1)
	require.True(t, closed[0].closed.Load())
}

func TestLbzRelayStopsAfterMaxRetryDuration(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	var (
		mu     sync.Mutex
		bodies []*trackingRelayBody
	)
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			resp, rb := relayTestResponse(r, http.StatusServiceUnavailable, "still broken")
			mu.Lock()
			bodies = append(bodies, rb)
			mu.Unlock()
			return resp, nil
		}),
	})

	start := time.Now()
	doLbzRelayWithClient(t.Context(), []byte(`{"payload":[]}`), relayTestLogger(), client, 5*time.Millisecond, 20*time.Millisecond, 150*time.Millisecond)
	elapsed := time.Since(start)

	mu.Lock()
	defer mu.Unlock()
	require.GreaterOrEqual(t, len(bodies), 2)
	require.LessOrEqual(t, len(bodies), 20)
	require.Less(t, elapsed, 2*time.Second)
	for i, rb := range bodies {
		require.True(t, rb.closed.Load(), "response body %d was not closed", i+1)
	}
}

func TestLbzRelayStopsOnClientError(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	var attempts atomic.Int32
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return nil, errors.New("network down")
		}),
	})

	doLbzRelayWithClient(t.Context(), []byte(`{"payload":[]}`), relayTestLogger(), client, time.Millisecond, 2*time.Millisecond, time.Second)

	require.EqualValues(t, 1, attempts.Load())
}

func TestLbzRelayContextCanceledDuringBackoff(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	attempted := make(chan struct{})
	var body *trackingRelayBody
	var mu sync.Mutex
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			resp, rb := relayTestResponse(r, http.StatusServiceUnavailable, "still broken")
			mu.Lock()
			body = rb
			mu.Unlock()
			close(attempted)
			return resp, nil
		}),
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		doLbzRelayWithClient(ctx, []byte(`{"payload":[]}`), relayTestLogger(), client, time.Hour, time.Hour, time.Hour)
		close(done)
	}()

	select {
	case <-attempted:
	case <-time.After(time.Second):
		t.Fatal("relay request did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("relay did not stop after context cancellation")
	}
	mu.Lock()
	defer mu.Unlock()
	require.True(t, body.closed.Load())
}

func TestLbzRelayHonorsRetryAfter(t *testing.T) {
	useLbzRelay(t, true, "http://lbz.invalid", "relay-token")

	var attempts atomic.Int32
	client := httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: relayTestRoundTripper(func(r *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				resp, _ := relayTestResponse(r, http.StatusTooManyRequests, "slow down")
				resp.Header.Set("Retry-After", "0")
				return resp, nil
			}
			resp, _ := relayTestResponse(r, http.StatusOK, "ok")
			return resp, nil
		}),
	})

	start := time.Now()
	doLbzRelayWithClient(t.Context(), []byte(`{"payload":[]}`), relayTestLogger(), client, 5*time.Second, 5*time.Second, time.Minute)
	require.EqualValues(t, 2, attempts.Load())
	require.Less(t, time.Since(start), 500*time.Millisecond)
}
