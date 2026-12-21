package httpclient

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultMaxAttempts    = 3
	DefaultInitialBackoff = 100 * time.Millisecond
	DefaultMaxBackoff     = 2 * time.Second
)

// RetryPolicy controls DoWithRetry. Requests with non-idempotent methods are
// attempted once unless AllowNonIdempotent is set.
type RetryPolicy struct {
	MaxAttempts          int
	InitialBackoff       time.Duration
	MaxBackoff           time.Duration
	MaxElapsed           time.Duration
	AllowNonIdempotent   bool
	RetryTransportErrors bool
}

// RequestBuilder creates a fresh request (and request body) for each attempt.
type RequestBuilder func(ctx context.Context) (*http.Request, error)

func (p RetryPolicy) withDefaults() RetryPolicy {
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = DefaultMaxAttempts
	}
	if p.InitialBackoff <= 0 {
		p.InitialBackoff = DefaultInitialBackoff
	}
	if p.MaxBackoff <= 0 {
		p.MaxBackoff = DefaultMaxBackoff
	}
	if p.MaxBackoff < p.InitialBackoff {
		p.MaxBackoff = p.InitialBackoff
	}
	return p
}

// DoWithRetry performs a request built by build, retrying transient failures
// and retryable statuses with exponential backoff. Every attempt gets a fresh
// request/body from build; non-final response bodies are always closed. The
// returned response body (if any) is left open for the caller to close.
func (c *Client) DoWithRetry(ctx context.Context, build RequestBuilder, policy RetryPolicy) (*http.Response, error) {
	if ctx == nil {
		return nil, errors.New("httpclient: nil context")
	}
	if build == nil {
		return nil, errors.New("httpclient: nil request builder")
	}
	policy = policy.withDefaults()
	start := time.Now()
	backoff := policy.InitialBackoff

	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := build(ctx)
		if err != nil {
			return nil, err
		}
		if req == nil {
			return nil, errors.New("httpclient: nil request")
		}
		if attempt == 1 && !policy.AllowNonIdempotent && !isIdempotentMethod(req.Method) {
			policy.MaxAttempts = 1
		}

		resp, err := c.Do(req)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if !policy.RetryTransportErrors || attempt >= policy.MaxAttempts {
				return nil, err
			}
			delay := backoff
			if policy.MaxElapsed > 0 && time.Since(start)+delay > policy.MaxElapsed {
				return nil, err
			}
			if waitErr := waitRetry(ctx, delay); waitErr != nil {
				return nil, waitErr
			}
			backoff = nextBackoff(backoff, policy.MaxBackoff)
			continue
		}
		if resp == nil {
			err := errors.New("httpclient: nil response")
			if attempt >= policy.MaxAttempts {
				return nil, err
			}
			delay := backoff
			if policy.MaxElapsed > 0 && time.Since(start)+delay > policy.MaxElapsed {
				return nil, err
			}
			if waitErr := waitRetry(ctx, delay); waitErr != nil {
				return nil, waitErr
			}
			backoff = nextBackoff(backoff, policy.MaxBackoff)
			continue
		}
		if !isRetryableStatus(resp.StatusCode) || attempt >= policy.MaxAttempts {
			return resp, nil
		}

		delay := backoff
		if retryAfter, ok := parseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
			delay = retryAfter
		}
		if policy.MaxElapsed > 0 && time.Since(start)+delay > policy.MaxElapsed {
			return resp, nil
		}
		if resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err := waitRetry(ctx, delay); err != nil {
			return nil, err
		}
		backoff = nextBackoff(backoff, policy.MaxBackoff)
	}
}

func isIdempotentMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace,
		http.MethodPut, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			seconds = 0
		}
		return time.Duration(seconds) * time.Second, true
	}
	if t, err := http.ParseTime(value); err == nil {
		delay := t.Sub(now)
		if delay < 0 {
			delay = 0
		}
		return delay, true
	}
	return 0, false
}

func nextBackoff(current, max time.Duration) time.Duration {
	if current <= 0 {
		return 0
	}
	if current > max/2 {
		return max
	}
	next := current * 2
	if next > max {
		return max
	}
	return next
}

func waitRetry(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
