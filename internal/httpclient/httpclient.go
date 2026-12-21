// Package httpclient provides the shared HTTP client/transport for outbound
// requests. Requests always carry a context and User-Agent, clients have a
// timeout, and response bodies are bounded.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

const (
	DefaultTimeout      = 10 * time.Second
	DefaultMaxBodyBytes = int64(1 << 20)
	DefaultUserAgent    = "Koito"
)

// ErrResponseTooLarge is returned when a response body exceeds the configured
// limit.
var ErrResponseTooLarge = errors.New("response body exceeds limit")

type Options struct {
	Timeout       time.Duration
	UserAgent     string
	MaxBodyBytes  int64
	Transport     http.RoundTripper
	CheckRedirect func(req *http.Request, via []*http.Request) error
}

type Client struct {
	client       *http.Client
	userAgent    string
	maxBodyBytes int64
}

func New(opts Options) *Client {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	base := opts.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	return &Client{
		client: &http.Client{
			Timeout: opts.Timeout,
			Transport: &transport{
				base:         base,
				userAgent:    opts.UserAgent,
				maxBodyBytes: opts.MaxBodyBytes,
			},
			CheckRedirect: opts.CheckRedirect,
		},
		userAgent:    opts.UserAgent,
		maxBodyBytes: opts.MaxBodyBytes,
	}
}

func (c *Client) HTTPClient() *http.Client {
	return c.client
}

func (c *Client) Timeout() time.Duration {
	return c.client.Timeout
}

func (c *Client) UserAgent() string {
	return c.userAgent
}

func (c *Client) MaxBodyBytes() int64 {
	return c.maxBodyBytes
}

func (c *Client) NewRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	if ctx == nil {
		return nil, errors.New("httpclient: nil context")
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	return req, nil
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("httpclient: nil request")
	}
	return c.client.Do(req)
}

func (c *Client) Get(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := c.NewRequest(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}

func (c *Client) Head(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := c.NewRequest(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}

// ReadBody reads at most MaxBodyBytes from resp and always closes resp.Body.
func (c *Client) ReadBody(resp *http.Response) ([]byte, error) {
	if resp == nil {
		return nil, errors.New("httpclient: nil response")
	}
	if resp.Body == nil {
		return nil, errors.New("httpclient: nil response body")
	}
	defer func() { _ = resp.Body.Close() }()
	return ReadLimited(resp.Body, c.maxBodyBytes)
}

// ReadLimited reads at most limit bytes and fails if the reader has more.
func ReadLimited(r io.Reader, limit int64) ([]byte, error) {
	if r == nil {
		return nil, errors.New("httpclient: nil reader")
	}
	if limit < 0 {
		limit = 0
	}
	if limit == math.MaxInt64 {
		return io.ReadAll(r)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %d bytes", ErrResponseTooLarge, limit)
	}
	return data, nil
}

type transport struct {
	base         http.RoundTripper
	userAgent    string
	maxBodyBytes int64
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("httpclient: nil request")
	}
	clone := req.Clone(req.Context())
	if clone.Header == nil {
		clone.Header = make(http.Header)
	}
	if t.userAgent != "" && clone.Header.Get("User-Agent") == "" {
		clone.Header.Set("User-Agent", t.userAgent)
	}
	resp, err := t.base.RoundTrip(clone)
	if err != nil {
		return resp, err
	}
	if resp != nil && resp.Body != nil && t.maxBodyBytes > 0 {
		resp.Body = &limitedReadCloser{rc: resp.Body, remaining: t.maxBodyBytes}
	}
	return resp, nil
}

type limitedReadCloser struct {
	rc        io.ReadCloser
	remaining int64
}

func (b *limitedReadCloser) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.remaining > 0 {
		if int64(len(p)) > b.remaining {
			p = p[:b.remaining]
		}
		n, err := b.rc.Read(p)
		b.remaining -= int64(n)
		return n, err
	}
	var probe [1]byte
	for {
		n, err := b.rc.Read(probe[:])
		if n > 0 {
			return 0, ErrResponseTooLarge
		}
		if err != nil {
			return 0, err
		}
	}
}

func (b *limitedReadCloser) Close() error {
	return b.rc.Close()
}
