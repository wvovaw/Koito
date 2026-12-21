package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func retryResponse(r *http.Request, status int, body *trackingBody) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       body,
		Request:    r,
	}
}

func TestDoWithRetrySuccessFirstAttempt(t *testing.T) {
	var attempts atomic.Int32
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return retryResponse(r, http.StatusOK, &trackingBody{Reader: strings.NewReader("ok")}), nil
		}),
	})

	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{MaxAttempts: 3, InitialBackoff: time.Millisecond, MaxBackoff: time.Millisecond})
	require.NoError(t, err)
	require.EqualValues(t, 1, attempts.Load())
	body, err := client.ReadBody(resp)
	require.NoError(t, err)
	require.Equal(t, "ok", string(body))
}

func TestDoWithRetryRecreatesRequestAndBodyAndClosesBodies(t *testing.T) {
	payload := `{"listen_type":"single"}`
	var (
		attempts       atomic.Int32
		bodies         []string
		responseBodies []*trackingBody
		requestPtrs    []*http.Request
	)
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempt := attempts.Add(1)
			got, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			bodies = append(bodies, string(got))
			requestPtrs = append(requestPtrs, r)

			status := http.StatusServiceUnavailable
			if attempt >= 3 {
				status = http.StatusOK
			}
			tb := &trackingBody{Reader: strings.NewReader("response")}
			responseBodies = append(responseBodies, tb)
			resp := retryResponse(r, status, tb)
			resp.Header.Set("Retry-After", "0")
			return resp, nil
		}),
	})

	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodPost, "http://example.invalid/submit", strings.NewReader(payload))
	}, RetryPolicy{
		MaxAttempts:        3,
		InitialBackoff:     time.Millisecond,
		MaxBackoff:         2 * time.Millisecond,
		AllowNonIdempotent: true,
	})
	require.NoError(t, err)
	require.EqualValues(t, 3, attempts.Load())
	require.Len(t, bodies, 3)
	for i, body := range bodies {
		require.Equal(t, payload, body, "attempt %d body", i+1)
	}
	require.NotSame(t, requestPtrs[0], requestPtrs[1])
	require.NotSame(t, requestPtrs[1], requestPtrs[2])
	require.True(t, responseBodies[0].closed.Load())
	require.True(t, responseBodies[1].closed.Load())
	require.False(t, responseBodies[2].closed.Load())
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, resp.Body.Close())
	require.True(t, responseBodies[2].closed.Load())
}

func TestDoWithRetryDoesNotRetryNonIdempotentByDefault(t *testing.T) {
	var attempts atomic.Int32
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return retryResponse(r, http.StatusServiceUnavailable, &trackingBody{Reader: strings.NewReader("busy")}), nil
		}),
	})

	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodPost, "http://example.invalid", strings.NewReader("body"))
	}, RetryPolicy{MaxAttempts: 3, InitialBackoff: time.Millisecond, MaxBackoff: time.Millisecond})
	require.NoError(t, err)
	require.EqualValues(t, 1, attempts.Load())
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.NoError(t, resp.Body.Close())
}

func TestDoWithRetryExhaustsAttemptsAndClosesIntermediateBodies(t *testing.T) {
	var (
		attempts atomic.Int32
		bodies   []*trackingBody
	)
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts.Add(1)
			tb := &trackingBody{Reader: strings.NewReader("unavailable")}
			bodies = append(bodies, tb)
			resp := retryResponse(r, http.StatusServiceUnavailable, tb)
			resp.Header.Set("Retry-After", "0")
			return resp, nil
		}),
	})

	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{MaxAttempts: 3, InitialBackoff: time.Millisecond, MaxBackoff: 2 * time.Millisecond})
	require.NoError(t, err)
	require.EqualValues(t, 3, attempts.Load())
	require.Len(t, bodies, 3)
	require.True(t, bodies[0].closed.Load())
	require.True(t, bodies[1].closed.Load())
	require.False(t, bodies[2].closed.Load())
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.NoError(t, resp.Body.Close())
	require.True(t, bodies[2].closed.Load())
}

func TestDoWithRetryContextCanceledDuringBackoff(t *testing.T) {
	attempted := make(chan struct{})
	body := &trackingBody{Reader: strings.NewReader("busy")}
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			close(attempted)
			return retryResponse(r, http.StatusServiceUnavailable, body), nil
		}),
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.DoWithRetry(ctx, func(ctx context.Context) (*http.Request, error) {
			return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
		}, RetryPolicy{
			MaxAttempts:    3,
			InitialBackoff: time.Hour,
			MaxBackoff:     time.Hour,
		})
		done <- err
	}()

	select {
	case <-attempted:
	case <-time.After(time.Second):
		t.Fatal("request did not start")
	}
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("DoWithRetry did not return after cancellation")
	}
	require.True(t, body.closed.Load())
}

func TestDoWithRetryContextAlreadyCanceledSkipsBuild(t *testing.T) {
	var builds atomic.Int32
	client := New(Options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.DoWithRetry(ctx, func(ctx context.Context) (*http.Request, error) {
		builds.Add(1)
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{MaxAttempts: 3})
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, builds.Load())
}

func TestDoWithRetryRespectsRetryAfter(t *testing.T) {
	var attempts atomic.Int32
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				resp := retryResponse(r, http.StatusTooManyRequests, &trackingBody{Reader: strings.NewReader("slow down")})
				resp.Header.Set("Retry-After", "0")
				return resp, nil
			}
			return retryResponse(r, http.StatusOK, &trackingBody{Reader: strings.NewReader("ok")}), nil
		}),
	})

	start := time.Now()
	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{
		MaxAttempts:    2,
		InitialBackoff: 2 * time.Second,
		MaxBackoff:     2 * time.Second,
	})
	elapsed := time.Since(start)
	require.NoError(t, err)
	require.EqualValues(t, 2, attempts.Load())
	require.Less(t, elapsed, 500*time.Millisecond, "Retry-After: 0 must override backoff")
	require.NoError(t, resp.Body.Close())
}

func TestDoWithRetryStopsAtMaxElapsed(t *testing.T) {
	var attempts atomic.Int32
	var lastBody *trackingBody
	client := New(Options{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts.Add(1)
			lastBody = &trackingBody{Reader: strings.NewReader("still broken")}
			return retryResponse(r, http.StatusServiceUnavailable, lastBody), nil
		}),
	})

	start := time.Now()
	resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{
		MaxAttempts:    100,
		InitialBackoff: 5 * time.Millisecond,
		MaxBackoff:     20 * time.Millisecond,
		MaxElapsed:     30 * time.Millisecond,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.GreaterOrEqual(t, attempts.Load(), int32(2))
	require.LessOrEqual(t, attempts.Load(), int32(20))
	require.Less(t, time.Since(start), time.Second)
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.False(t, lastBody.closed.Load())
	require.NoError(t, resp.Body.Close())
}

func TestDoWithRetryTransportErrors(t *testing.T) {
	t.Run("disabled by default", func(t *testing.T) {
		var attempts atomic.Int32
		client := New(Options{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				attempts.Add(1)
				return nil, errors.New("network down")
			}),
		})
		_, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
			return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
		}, RetryPolicy{MaxAttempts: 3, InitialBackoff: time.Millisecond, MaxBackoff: time.Millisecond})
		require.ErrorContains(t, err, "network down")
		require.EqualValues(t, 1, attempts.Load())
	})

	t.Run("enabled retries then succeeds", func(t *testing.T) {
		var attempts atomic.Int32
		client := New(Options{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if attempts.Add(1) == 1 {
					return nil, errors.New("temporary network error")
				}
				return retryResponse(r, http.StatusOK, &trackingBody{Reader: strings.NewReader("ok")}), nil
			}),
		})
		resp, err := client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
			return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
		}, RetryPolicy{
			MaxAttempts:          2,
			InitialBackoff:       time.Millisecond,
			MaxBackoff:           time.Millisecond,
			RetryTransportErrors: true,
		})
		require.NoError(t, err)
		require.EqualValues(t, 2, attempts.Load())
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NoError(t, resp.Body.Close())
	})
}

func TestDoWithRetryBuilderErrorAndInvalidArgs(t *testing.T) {
	client := New(Options{})
	_, err := client.DoWithRetry(context.Background(), nil, RetryPolicy{})
	require.Error(t, err)

	var nilCtx context.Context
	_, err = client.DoWithRetry(nilCtx, func(ctx context.Context) (*http.Request, error) {
		return client.NewRequest(ctx, http.MethodGet, "http://example.invalid", nil)
	}, RetryPolicy{})
	require.Error(t, err)

	var builds atomic.Int32
	buildErr := errors.New("build failed")
	_, err = client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		builds.Add(1)
		return nil, buildErr
	}, RetryPolicy{MaxAttempts: 3})
	require.ErrorIs(t, err, buildErr)
	require.EqualValues(t, 1, builds.Load())

	_, err = client.DoWithRetry(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return nil, nil
	}, RetryPolicy{MaxAttempts: 3})
	require.Error(t, err)
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		value string
		want  time.Duration
		ok    bool
	}{
		{name: "empty", value: "", ok: false},
		{name: "seconds", value: "5", want: 5 * time.Second, ok: true},
		{name: "zero", value: "0", want: 0, ok: true},
		{name: "negative clamps to zero", value: "-3", want: 0, ok: true},
		{name: "http date", value: now.Add(10 * time.Second).Format(http.TimeFormat), want: 10 * time.Second, ok: true},
		{name: "past date clamps to zero", value: now.Add(-time.Minute).Format(http.TimeFormat), want: 0, ok: true},
		{name: "invalid", value: "soon", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseRetryAfter(tt.value, now)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestIsIdempotentMethod(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace, http.MethodPut, http.MethodDelete, "get"} {
		require.True(t, isIdempotentMethod(method), method)
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch, "CONNECT", ""} {
		require.False(t, isIdempotentMethod(method), method)
	}
}
