package queue

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/gabehf/koito/internal/httpclient"
)

// ErrQueueClosed is returned by Enqueue after Shutdown has been called.
var ErrQueueClosed = errors.New("queue is shut down")

// RequestResult holds the result of a queued request.
type RequestResult struct {
	Body []byte
	Err  error
}

// RequestFunc is a function that performs an HTTP request using the provided client,
// and sends its result to the given result channel.
type RequestFunc func(ctx context.Context, client *http.Client, done chan<- RequestResult)

type queuedRequest struct {
	ctx    context.Context
	job    RequestFunc
	result chan RequestResult
}

const (
	defaultQueueBuffer = 100
	DefaultConcurrency = 8
)

// Options configures a RequestQueue.
type Options struct {
	RPS         int
	Burst       int
	Concurrency int
	Client      *http.Client
}

type RequestQueue struct {
	client  *http.Client
	limiter *rate.Limiter
	queue   chan queuedRequest
	slots   chan struct{}
	wg      sync.WaitGroup

	mu     sync.RWMutex
	closed bool
}

// NewRequestQueue creates a new rate-limited request queue.
// `rps` = requests per second, `burst` = burst capacity
func NewRequestQueue(rps int, burst int) *RequestQueue {
	return NewRequestQueueWithOptions(Options{RPS: rps, Burst: burst})
}

// NewRequestQueueWithClient creates a new rate-limited request queue using the
// provided HTTP client. A nil client falls back to the shared defaults.
func NewRequestQueueWithClient(rps int, burst int, client *http.Client) *RequestQueue {
	return NewRequestQueueWithOptions(Options{RPS: rps, Burst: burst, Client: client})
}

// NewRequestQueueWithOptions creates a rate-limited queue with bounded
// concurrency. Non-positive values fall back to safe defaults.
func NewRequestQueueWithOptions(opts Options) *RequestQueue {
	// Avoid division by zero and a limiter that can never grant a token.
	if opts.RPS < 1 {
		opts.RPS = 1
	}
	if opts.Burst < 1 {
		opts.Burst = 1
	}
	if opts.Concurrency < 1 {
		opts.Concurrency = DefaultConcurrency
	}
	if opts.Client == nil {
		opts.Client = httpclient.New(httpclient.Options{Timeout: 10 * time.Second}).HTTPClient()
	}
	q := &RequestQueue{
		client:  opts.Client,
		limiter: rate.NewLimiter(rate.Every(time.Second/time.Duration(opts.RPS)), opts.Burst),
		queue:   make(chan queuedRequest, defaultQueueBuffer),
		slots:   make(chan struct{}, opts.Concurrency),
	}
	q.start()
	return q
}

// Enqueue adds a new request to the queue and returns a result channel.
func (q *RequestQueue) Enqueue(ctx context.Context, job RequestFunc) <-chan RequestResult {
	resultChan := make(chan RequestResult, 1)
	if err := ctx.Err(); err != nil {
		resultChan <- RequestResult{Err: err}
		return resultChan
	}

	req := queuedRequest{ctx: ctx, job: job, result: resultChan}

	q.mu.RLock()
	if q.closed {
		q.mu.RUnlock()
		resultChan <- RequestResult{Err: ErrQueueClosed}
		return resultChan
	}
	select {
	case q.queue <- req:
		q.mu.RUnlock()
	case <-ctx.Done():
		q.mu.RUnlock()
		resultChan <- RequestResult{Err: ctx.Err()}
	}
	return resultChan
}

// start begins the worker loop.
func (q *RequestQueue) start() {
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		for req := range q.queue {
			if err := req.ctx.Err(); err != nil {
				req.result <- RequestResult{Err: err}
				continue
			}
			if err := q.limiter.Wait(req.ctx); err != nil {
				if ctxErr := req.ctx.Err(); ctxErr != nil {
					err = ctxErr
				} else if _, hasDeadline := req.ctx.Deadline(); hasDeadline {
					// rate.Limiter.Wait fails early when the deadline is shorter than the wait.
					err = context.DeadlineExceeded
				}
				req.result <- RequestResult{Err: err}
				continue
			}
			if err := req.ctx.Err(); err != nil {
				req.result <- RequestResult{Err: err}
				continue
			}
			select {
			case q.slots <- struct{}{}:
			case <-req.ctx.Done():
				req.result <- RequestResult{Err: req.ctx.Err()}
				continue
			}
			q.wg.Add(1)
			go func(req queuedRequest) {
				defer q.wg.Done()
				defer func() { <-q.slots }()
				req.job(req.ctx, q.client, req.result)
			}(req)
		}
	}()
}

// Shutdown stops accepting new requests, drains queued requests and waits for
// in-flight requests to finish. It is safe to call multiple times concurrently.
func (q *RequestQueue) Shutdown() {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		close(q.queue)
	}
	q.mu.Unlock()
	q.wg.Wait()
}
