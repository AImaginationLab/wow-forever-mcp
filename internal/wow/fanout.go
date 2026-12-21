package wow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
)

// lookupWorkers bounds concurrent lookups so the per-second limiter never
// has to queue more than a few requests.
const lookupWorkers = 4

// maxConsecutiveErrors stops a fan-out after this many failures in a row
// (404s do not count): the API is down or the budget is spent.
const maxConsecutiveErrors = 5

// callDeadline bounds one fan-out; results so far are kept. A variable for tests.
var callDeadline = 90 * time.Second

// fanResult summarises a fan-out.
type fanResult struct {
	total, done, failed int
	firstErr            error
	stopped             string // why dispatching stopped early, if it did
}

// notes describes failures and early stops for the tool output.
func (r fanResult) notes(what string) []string {
	var out []string
	if r.failed > 0 {
		out = append(out, fmt.Sprintf("%d of %d %s failed and were left out (first error: %v)", r.failed, r.total, what, r.firstErr))
	}
	if r.stopped != "" {
		out = append(out, fmt.Sprintf("stopped early: %s; %d of %d %s done, results are partial", r.stopped, r.done, r.total, what))
	}
	return out
}

// fanOut calls fn(ctx, i) for i in [0, n) on lookupWorkers workers. It stops
// dispatching when ctx ends, at callDeadline, or after maxConsecutiveErrors
// non-404 errors in a row (lookups in flight then still finish). Lookups cut
// off by the deadline or a cancel count as neither done nor failed. A panic
// in fn becomes an error for that index.
func fanOut(parent context.Context, n int, fn func(context.Context, int) error) fanResult {
	ctx, cancel := context.WithTimeout(parent, callDeadline)
	defer cancel()
	r := fanResult{total: n}
	var mu sync.Mutex
	streak := 0
	// An error streak only stops dispatching: lookups already in flight may
	// still succeed and are kept. The deadline and a caller cancel abort them.
	stop := make(chan struct{})
	var stopOnce sync.Once
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(lookupWorkers, n) {
		wg.Go(func() {
			for i := range jobs {
				err := safeCall(ctx, i, fn)
				mu.Lock()
				if err != nil && ctx.Err() != nil {
					// Cut off by the deadline or a cancel: not done, not a failure.
					// (Errors from the API client are scrubbed and do not wrap
					// ctx errors, so the fan-out's own ctx decides.)
					mu.Unlock()
					continue
				}
				r.done++
				switch {
				case err == nil:
					streak = 0
				case errors.Is(err, blizzard.ErrNotFound):
					r.failed++
					streak = 0
					r.firstErr = cmp.Or(r.firstErr, err)
				default:
					r.failed++
					streak++
					r.firstErr = cmp.Or(r.firstErr, err)
					if streak >= maxConsecutiveErrors && r.stopped == "" {
						r.stopped = fmt.Sprintf("%d lookups failed in a row (%v)", streak, err)
						stopOnce.Do(func() { close(stop) })
					}
				}
				mu.Unlock()
			}
		})
	}
dispatch:
	for i := range n {
		select {
		case <-stop:
			break dispatch
		default:
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- i:
		case <-ctx.Done():
			break dispatch
		case <-stop:
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	if r.stopped == "" && r.done < n {
		switch {
		case parent.Err() != nil:
			r.stopped = "the request was cancelled"
		case ctx.Err() != nil:
			r.stopped = fmt.Sprintf("the %v time limit was reached", callDeadline)
		}
	}
	return r
}

func safeCall(ctx context.Context, i int, fn func(context.Context, int) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error during lookup %d", i)
		}
	}()
	return fn(ctx, i)
}
