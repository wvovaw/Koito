package httpclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type trackingBody struct {
	*strings.Reader
	closed atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func TestNewDefaultsAndOptions(t *testing.T) {
	defaults := New(Options{})
	require.Equal(t, DefaultTimeout, defaults.Timeout())
	require.Equal(t, DefaultUserAgent, defaults.UserAgent())
	require.Equal(t, DefaultMaxBodyBytes, defaults.MaxBodyBytes())
	require.NotNil(t, defaults.HTTPClient())
	require.Equal(t, DefaultTimeout, defaults.HTTPClient().Timeout)

	custom := New(Options{
		Timeout:      2 * time.Second,
		UserAgent:    "custom-agent/1.0",
		MaxBodyBytes: 42,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("unused")
		}),
	})
	require.Equal(t, 2*time.Second, custom.Timeout())
	require.Equal(t, "custom-agent/1.0", custom.UserAgent())
	require.Equal(t, int64(42), custom.MaxBodyBytes())
	require.Equal(t, 2*time.Second, custom.HTTPClient().Timeout)
}

func TestNewRequestUsesContextAndUserAgent(t *testing.T) {
	client := New(Options{UserAgent: "koito-test/1.0"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := client.NewRequest(ctx, http.MethodPost, "http://example.invalid/path", strings.NewReader("body"))
	require.NoError(t, err)
	require.Equal(t, ctx, req.Context())
	require.Equal(t, http.MethodPost, req.Method)
	require.Equal(t, "http://example.invalid/path", req.URL.String())
	require.Equal(t, "koito-test/1.0", req.Header.Get("User-Agent"))

	var nilCtx context.Context
	_, err = client.NewRequest(nilCtx, http.MethodGet, "http://example.invalid", nil)
	require.Error(t, err)
}

func TestTransportSetsAndPreservesUserAgent(t *testing.T) {
	var mu sync.Mutex
	var agents []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agents = append(agents, r.Header.Get("User-Agent"))
		mu.Unlock()
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	client := New(Options{UserAgent: "client-agent"})

	resp, err := client.Get(context.Background(), srv.URL)
	require.NoError(t, err)
	_, err = client.ReadBody(resp)
	require.NoError(t, err)

	req, err := client.NewRequest(context.Background(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	req.Header.Set("User-Agent", "explicit-agent")
	resp, err = client.Do(req)
	require.NoError(t, err)
	_, err = client.ReadBody(resp)
	require.NoError(t, err)

	// A request built without the client helper still gets the default agent.
	rawReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err = client.Do(rawReq)
	require.NoError(t, err)
	_, err = client.ReadBody(resp)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{"client-agent", "explicit-agent", "client-agent"}, agents)
}

func TestClientTimeout(t *testing.T) {
	handlerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(handlerDone)
	}))
	defer srv.Close()

	client := New(Options{Timeout: 50 * time.Millisecond})
	start := time.Now()
	_, err := client.Get(context.Background(), srv.URL)
	require.Error(t, err)
	require.Less(t, time.Since(start), 2*time.Second)

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not observe client timeout")
	}
}

func TestClientPropagatesContextCancellation(t *testing.T) {
	started := make(chan struct{})
	handlerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(handlerDone)
	}))
	defer srv.Close()

	client := New(Options{Timeout: 5 * time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := client.Get(ctx, srv.URL)
		errCh <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()

	select {
	case err := <-errCh:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("request did not return after context cancellation")
	}
	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not observe cancellation")
	}
}

func TestResponseBodyLimit(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		limit   int64
		wantErr bool
	}{
		{name: "under limit", body: "abc", limit: 4},
		{name: "at limit", body: "abcd", limit: 4},
		{name: "over limit", body: "abcde", limit: 4, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			client := New(Options{MaxBodyBytes: tt.limit})
			resp, err := client.Get(context.Background(), srv.URL)
			require.NoError(t, err)

			body, err := client.ReadBody(resp)
			if tt.wantErr {
				require.ErrorIs(t, err, ErrResponseTooLarge)
				require.Nil(t, body)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.body, string(body))
		})
	}
}

func TestTransportEnforcesBodyLimitOnDirectRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("a"), 10))
	}))
	defer srv.Close()

	client := New(Options{MaxBodyBytes: 4})
	resp, err := client.Get(context.Background(), srv.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	_, err = io.ReadAll(resp.Body)
	require.ErrorIs(t, err, ErrResponseTooLarge)
}

func TestReadBodyClosesBodyAndHandlesNil(t *testing.T) {
	body := &trackingBody{Reader: strings.NewReader("hello")}
	client := New(Options{
		MaxBodyBytes: 10,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       body,
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	})

	resp, err := client.Get(context.Background(), "http://example.invalid")
	require.NoError(t, err)
	data, err := client.ReadBody(resp)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))
	require.True(t, body.closed.Load())

	_, err = client.ReadBody(nil)
	require.Error(t, err)
	_, err = client.ReadBody(&http.Response{})
	require.Error(t, err)
}

func TestReadLimited(t *testing.T) {
	got, err := ReadLimited(strings.NewReader("abcd"), 4)
	require.NoError(t, err)
	require.Equal(t, []byte("abcd"), got)

	got, err = ReadLimited(strings.NewReader(""), 4)
	require.NoError(t, err)
	require.Empty(t, got)

	_, err = ReadLimited(strings.NewReader("abcde"), 4)
	require.ErrorIs(t, err, ErrResponseTooLarge)
	require.ErrorContains(t, err, "exceeds")

	_, err = ReadLimited(nil, 4)
	require.Error(t, err)

	_, err = ReadLimited(failingReader{}, 4)
	require.ErrorContains(t, err, "read failed")

	_, err = ReadLimited(strings.NewReader("a"), -1)
	require.ErrorIs(t, err, ErrResponseTooLarge)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestDoRejectsNilRequest(t *testing.T) {
	client := New(Options{})
	_, err := client.Do(nil)
	require.Error(t, err)
}

func TestGetInvalidURL(t *testing.T) {
	client := New(Options{})
	_, err := client.Get(context.Background(), "://bad-url")
	require.Error(t, err)
}

func TestClientCheckRedirectOption(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("final"))
	}))
	defer srv.Close()

	calls := 0
	client := New(Options{CheckRedirect: func(*http.Request, []*http.Request) error {
		calls++
		return errors.New("redirect blocked")
	}})
	_, err := client.Get(context.Background(), srv.URL+"/start")
	require.ErrorContains(t, err, "redirect blocked")
	require.Equal(t, 1, calls)
}

func TestHead(t *testing.T) {
	var method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		w.Header().Set("Content-Length", "123")
	}))
	defer srv.Close()

	client := New(Options{UserAgent: "head-agent"})
	resp, err := client.Head(context.Background(), srv.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.MethodHead, method)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "123", resp.Header.Get("Content-Length"))

	_, err = client.Head(context.Background(), "://bad-url")
	require.Error(t, err)
}
