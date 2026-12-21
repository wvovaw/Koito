package queue

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func recvResult(t *testing.T, ch <-chan RequestResult, timeout time.Duration) RequestResult {
	t.Helper()
	select {
	case res := <-ch:
		return res
	case <-time.After(timeout):
		t.Fatal("timed out waiting for queue result")
		return RequestResult{}
	}
}

func TestNewRequestQueueNonPositiveLimits(t *testing.T) {
	tests := []struct {
		name  string
		rps   int
		burst int
	}{
		{name: "zero", rps: 0, burst: 0},
		{name: "negative", rps: -5, burst: -5},
		{name: "zero burst", rps: 10, burst: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var q *RequestQueue
			require.NotPanics(t, func() {
				q = NewRequestQueue(tt.rps, tt.burst)
			})
			t.Cleanup(q.Shutdown)

			require.Positive(t, float64(q.limiter.Limit()))
			require.GreaterOrEqual(t, q.limiter.Burst(), 1)

			ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
				done <- RequestResult{Body: []byte("ok")}
			})
			res := recvResult(t, ch, time.Second)
			require.NoError(t, res.Err)
			require.Equal(t, "ok", string(res.Body))
		})
	}
}

func TestRequestQueueRateLimitSpacesJobs(t *testing.T) {
	q := NewRequestQueue(5, 1)
	defer q.Shutdown()

	first := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		done <- RequestResult{Body: []byte("first")}
	})
	res := recvResult(t, first, time.Second)
	require.NoError(t, res.Err)

	start := time.Now()
	second := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		done <- RequestResult{Body: []byte("second")}
	})
	res = recvResult(t, second, 2*time.Second)
	require.NoError(t, res.Err)
	require.Equal(t, "second", string(res.Body))

	elapsed := time.Since(start)
	require.GreaterOrEqual(t, elapsed, 100*time.Millisecond)
	require.Less(t, elapsed, 2*time.Second)
}

func TestEnqueueRunsJobAndDeliversResult(t *testing.T) {
	q := NewRequestQueue(1000, 100)
	defer q.Shutdown()

	const jobs = 5
	chans := make([]<-chan RequestResult, 0, jobs)
	for i := range jobs {
		chans = append(chans, q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
			if client == nil {
				done <- RequestResult{Err: errors.New("nil client")}
				return
			}
			done <- RequestResult{Body: []byte(fmt.Sprintf("job-%d", i))}
		}))
	}

	for i, ch := range chans {
		res := recvResult(t, ch, 2*time.Second)
		require.NoError(t, res.Err)
		require.Equal(t, fmt.Sprintf("job-%d", i), string(res.Body))
	}
}

func TestEnqueueCanceledContextSkipsJob(t *testing.T) {
	q := NewRequestQueue(100, 100)
	defer q.Shutdown()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var ran atomic.Bool
	ch := q.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		ran.Store(true)
		done <- RequestResult{Body: []byte("unexpected")}
	})

	res := recvResult(t, ch, time.Second)
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, ran.Load())
}

func TestEnqueueCancellationPropagatesToRunningJob(t *testing.T) {
	q := NewRequestQueue(100, 100)
	defer q.Shutdown()

	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	ch := q.Enqueue(ctx, func(jobCtx context.Context, client *http.Client, done chan<- RequestResult) {
		close(started)
		<-jobCtx.Done()
		done <- RequestResult{Err: jobCtx.Err()}
	})

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("job did not start")
	}
	cancel()

	res := recvResult(t, ch, time.Second)
	require.ErrorIs(t, res.Err, context.Canceled)
}

func TestEnqueueCanceledWhileRateLimited(t *testing.T) {
	q := NewRequestQueue(1, 1)
	defer q.Shutdown()

	first := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		done <- RequestResult{Body: []byte("first")}
	})
	res := recvResult(t, first, time.Second)
	require.NoError(t, res.Err)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	var ran atomic.Bool
	start := time.Now()
	ch := q.Enqueue(ctx, func(jobCtx context.Context, client *http.Client, done chan<- RequestResult) {
		ran.Store(true)
		done <- RequestResult{Body: []byte("second")}
	})

	res = recvResult(t, ch, 500*time.Millisecond)
	require.ErrorIs(t, res.Err, context.DeadlineExceeded)
	require.False(t, ran.Load())
	require.Less(t, time.Since(start), time.Second)
}

func TestEnqueueCanceledWhenQueueFull(t *testing.T) {
	q := NewRequestQueue(1, 1)
	defer q.Shutdown()

	// Block the worker in the limiter for the duration of the test so the
	// channel buffer stays full.
	q.limiter = rate.NewLimiter(rate.Every(time.Hour), 1)
	require.True(t, q.limiter.Allow())

	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()

	q.Enqueue(baseCtx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {})
	require.Eventually(t, func() bool {
		return len(q.queue) == 0
	}, time.Second, time.Millisecond, "worker did not pick up first job")

	for range cap(q.queue) {
		q.Enqueue(baseCtx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	ch := q.Enqueue(ctx, func(jobCtx context.Context, client *http.Client, done chan<- RequestResult) {
		done <- RequestResult{Body: []byte("should not run")}
	})

	res := recvResult(t, ch, time.Second)
	require.ErrorIs(t, res.Err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), time.Second)
}

func TestEnqueueBlocksWhenQueueFull(t *testing.T) {
	q := NewRequestQueue(1, 1)
	q.limiter = rate.NewLimiter(rate.Every(time.Hour), 1)
	require.True(t, q.limiter.Allow())

	baseCtx, cancelBase := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancelBase()
		q.Shutdown()
	})

	q.Enqueue(baseCtx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {})
	require.Eventually(t, func() bool {
		return len(q.queue) == 0
	}, time.Second, time.Millisecond, "worker did not pick up first job")

	for range cap(q.queue) {
		q.Enqueue(baseCtx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {})
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enqueued := make(chan (<-chan RequestResult), 1)
	go func() {
		enqueued <- q.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
			done <- RequestResult{Body: []byte("unexpected")}
		})
	}()

	select {
	case <-enqueued:
		t.Fatal("Enqueue returned while queue was full")
	case <-time.After(50 * time.Millisecond):
	}

	cancel()
	select {
	case ch := <-enqueued:
		res := recvResult(t, ch, time.Second)
		require.ErrorIs(t, res.Err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("Enqueue did not return after context cancellation")
	}
}

func TestShutdownWaitsForInFlightJob(t *testing.T) {
	q := NewRequestQueue(1000, 100)

	started := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		close(started)
		<-release
		finished.Store(true)
		done <- RequestResult{Body: []byte("done")}
	})

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("job did not start")
	}

	shutdownDone := make(chan struct{})
	go func() {
		q.Shutdown()
		close(shutdownDone)
	}()

	require.Eventually(t, func() bool {
		q.mu.RLock()
		defer q.mu.RUnlock()
		return q.closed
	}, time.Second, time.Millisecond)

	select {
	case <-shutdownDone:
		t.Fatal("Shutdown returned before in-flight job finished")
	default:
	}
	require.False(t, finished.Load())

	close(release)
	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return after job finished")
	}
	require.True(t, finished.Load())

	res := recvResult(t, ch, time.Second)
	require.NoError(t, res.Err)
	require.Equal(t, "done", string(res.Body))
}

func TestShutdownDrainsQueuedJobs(t *testing.T) {
	q := NewRequestQueue(20, 1)

	// Drain the initial token so the worker waits on the limiter, leaving
	// accepted jobs buffered when Shutdown is called.
	require.True(t, q.limiter.Allow())

	const jobs = 3
	var completed atomic.Int32
	chans := make([]<-chan RequestResult, 0, jobs)
	for i := range jobs {
		chans = append(chans, q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
			completed.Add(1)
			done <- RequestResult{Body: []byte(fmt.Sprintf("job-%d", i))}
		}))
	}

	require.Eventually(t, func() bool {
		return len(q.queue) == jobs-1
	}, time.Second, time.Millisecond, "worker did not pick up first job")

	shutdownDone := make(chan struct{})
	go func() {
		q.Shutdown()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown did not drain queued jobs")
	}

	require.Equal(t, int32(jobs), completed.Load())
	for i, ch := range chans {
		res := recvResult(t, ch, time.Second)
		require.NoError(t, res.Err)
		require.Equal(t, fmt.Sprintf("job-%d", i), string(res.Body))
	}
}

func TestShutdownDoesNotBlockWhenCallerStopsReading(t *testing.T) {
	q := NewRequestQueue(100, 100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})
	q.Enqueue(ctx, func(jobCtx context.Context, client *http.Client, done chan<- RequestResult) {
		close(started)
		<-jobCtx.Done()
		done <- RequestResult{Err: jobCtx.Err()}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("job did not start")
	}
	cancel()

	shutdownDone := make(chan struct{})
	go func() {
		q.Shutdown()
		close(shutdownDone)
	}()
	select {
	case <-shutdownDone:
	case <-time.After(time.Second):
		t.Fatal("Shutdown blocked on an unread result channel")
	}
}

func TestShutdownIdempotentAndRejectsEnqueue(t *testing.T) {
	q := NewRequestQueue(100, 100)
	q.Shutdown()
	q.Shutdown()

	var ran atomic.Bool
	ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		ran.Store(true)
		done <- RequestResult{Body: []byte("unexpected")}
	})

	res := recvResult(t, ch, time.Second)
	require.ErrorIs(t, res.Err, ErrQueueClosed)
	require.False(t, ran.Load())
}

func TestConcurrentEnqueueAndShutdown(t *testing.T) {
	q := NewRequestQueue(1000, 100)

	const workers = 8
	const perWorker = 25
	var accepted atomic.Int32
	var runs atomic.Int32
	var wg sync.WaitGroup
	errCh := make(chan error, workers*perWorker)

	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range perWorker {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				ch := q.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
					runs.Add(1)
					done <- RequestResult{Body: []byte("ok")}
				})
				select {
				case res := <-ch:
					switch {
					case res.Err == nil:
						accepted.Add(1)
						if string(res.Body) != "ok" {
							errCh <- fmt.Errorf("unexpected body %q", res.Body)
						}
					case errors.Is(res.Err, ErrQueueClosed):
					default:
						errCh <- fmt.Errorf("unexpected result error: %w", res.Err)
					}
				case <-ctx.Done():
					errCh <- fmt.Errorf("waiting for result: %w", ctx.Err())
				}
				cancel()
			}
		}()
	}

	close(start)
	time.Sleep(5 * time.Millisecond)

	var shutdownWG sync.WaitGroup
	for range 4 {
		shutdownWG.Add(1)
		go func() {
			defer shutdownWG.Done()
			q.Shutdown()
		}()
	}
	shutdownWG.Wait()
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Error(err)
	}
	require.Equal(t, accepted.Load(), runs.Load())
}

// Ensure the queue keeps using an HTTP client with a timeout.
func TestRequestQueueHTTPClientHasTimeout(t *testing.T) {
	q := NewRequestQueue(10, 10)
	defer q.Shutdown()

	ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		if client.Timeout <= 0 {
			done <- RequestResult{Err: errors.New("missing client timeout")}
			return
		}
		done <- RequestResult{}
	})
	res := recvResult(t, ch, time.Second)
	require.NoError(t, res.Err)
}

func TestRequestQueueWithClientUsesProvidedClient(t *testing.T) {
	custom := &http.Client{Timeout: 3 * time.Second}
	q := NewRequestQueueWithClient(10, 10, custom)
	defer q.Shutdown()

	ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		if client != custom {
			done <- RequestResult{Err: errors.New("unexpected client")}
			return
		}
		done <- RequestResult{}
	})
	res := recvResult(t, ch, time.Second)
	require.NoError(t, res.Err)
}

func TestRequestQueueWithOptionsDefaults(t *testing.T) {
	q := NewRequestQueueWithOptions(Options{})
	defer q.Shutdown()
	require.Equal(t, DefaultConcurrency, cap(q.slots))

	ch := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		done <- RequestResult{Body: []byte("ok")}
	})
	res := recvResult(t, ch, time.Second)
	require.NoError(t, res.Err)
	require.Equal(t, "ok", string(res.Body))
}

func TestRequestQueueLimitsConcurrency(t *testing.T) {
	const (
		concurrency = 2
		jobs        = 6
	)
	q := NewRequestQueueWithOptions(Options{
		RPS:         1000,
		Burst:       1000,
		Concurrency: concurrency,
	})
	defer q.Shutdown()

	started := make(chan struct{}, jobs)
	release := make(chan struct{})
	var active, maxActive atomic.Int32

	chans := make([]<-chan RequestResult, 0, jobs)
	for i := range jobs {
		chans = append(chans, q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			started <- struct{}{}
			<-release
			active.Add(-1)
			done <- RequestResult{Body: []byte(fmt.Sprintf("job-%d", i))}
		}))
	}

	for range concurrency {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("expected jobs to start")
		}
	}
	select {
	case <-started:
		t.Fatal("concurrency limit exceeded")
	case <-time.After(50 * time.Millisecond):
	}
	require.EqualValues(t, concurrency, active.Load())

	close(release)
	for i, ch := range chans {
		res := recvResult(t, ch, 2*time.Second)
		require.NoError(t, res.Err)
		require.Equal(t, fmt.Sprintf("job-%d", i), string(res.Body))
	}
	require.LessOrEqual(t, maxActive.Load(), int32(concurrency))
	require.EqualValues(t, concurrency, maxActive.Load())
}

func TestEnqueueCanceledWhileWaitingForConcurrencySlot(t *testing.T) {
	q := NewRequestQueueWithOptions(Options{
		RPS:         1000,
		Burst:       1000,
		Concurrency: 1,
	})
	defer q.Shutdown()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	first := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		close(firstStarted)
		<-releaseFirst
		done <- RequestResult{Body: []byte("first")}
	})
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first job did not start")
	}

	ctx, cancel := context.WithCancel(context.Background())
	var secondRan atomic.Bool
	second := q.Enqueue(ctx, func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		secondRan.Store(true)
		done <- RequestResult{Body: []byte("second")}
	})
	time.Sleep(20 * time.Millisecond)
	cancel()

	res := recvResult(t, second, time.Second)
	require.ErrorIs(t, res.Err, context.Canceled)
	require.False(t, secondRan.Load())

	close(releaseFirst)
	res = recvResult(t, first, time.Second)
	require.NoError(t, res.Err)
	require.Equal(t, "first", string(res.Body))
}

func TestShutdownWithConcurrencyLimitWaitsAndDrains(t *testing.T) {
	q := NewRequestQueueWithOptions(Options{
		RPS:         1000,
		Burst:       1000,
		Concurrency: 1,
	})

	started := make(chan struct{})
	release := make(chan struct{})
	var completed atomic.Int32
	first := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		close(started)
		<-release
		completed.Add(1)
		done <- RequestResult{Body: []byte("first")}
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first job did not start")
	}
	second := q.Enqueue(context.Background(), func(ctx context.Context, client *http.Client, done chan<- RequestResult) {
		completed.Add(1)
		done <- RequestResult{Body: []byte("second")}
	})

	shutdownDone := make(chan struct{})
	go func() {
		q.Shutdown()
		close(shutdownDone)
	}()
	select {
	case <-shutdownDone:
		t.Fatal("Shutdown returned before in-flight job finished")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not drain queued job after concurrency slot freed")
	}
	require.EqualValues(t, 2, completed.Load())

	for i, ch := range []<-chan RequestResult{first, second} {
		res := recvResult(t, ch, time.Second)
		require.NoError(t, res.Err)
		require.NotEmpty(t, res.Body, "job %d", i)
	}
}
