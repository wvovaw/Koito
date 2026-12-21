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

type RequestQueue struct {
	client  *http.Client
	limiter *rate.Limiter
	queue   chan queuedRequest
	wg      sync.WaitGroup

	mu     sync.RWMutex
	closed bool
}

// NewRequestQueue creates a new rate-limited request queue.
// `rps` = requests per second, `burst` = burst capacity
func NewRequestQueue(rps int, burst int) *RequestQueue {
	return NewRequestQueueWithClient(rps, burst, httpclient.New(httpclient.Options{
		Timeout: 10 * time.Second,
	}).HTTPClient())
}

// NewRequestQueueWithClient creates a new rate-limited request queue using the
// provided HTTP client. A nil client falls back to the shared defaults.
func NewRequestQueueWithClient(rps int, burst int, client *http.Client) *RequestQueue {
	// Avoid division by zero and a limiter that can never grant a token.
	if rps < 1 {
		rps = 1
	}
	if burst < 1 {
		burst = 1
	}
	if client == nil {
		client = httpclient.New(httpclient.Options{Timeout: 10 * time.Second}).HTTPClient()
	}
	q := &RequestQueue{
		client:  client,
		limiter: rate.NewLimiter(rate.Every(time.Second/time.Duration(rps)), burst),
		queue:   make(chan queuedRequest, 100),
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
			q.wg.Add(1)
			go func() {
				defer q.wg.Done()
				req.job(req.ctx, q.client, req.result)
			}()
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
