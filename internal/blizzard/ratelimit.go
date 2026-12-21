package blizzard

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrBusy means too many requests are already waiting for a per-second slot.
var ErrBusy = errors.New("too many Blizzard API requests are queued; try again in a few seconds (WOW_MAX_REQUESTS_PER_SECOND)")

// BudgetError means the rolling hourly request cap is reached.
type BudgetError struct {
	Cap        int
	RetryAfter time.Duration
}

func (e *BudgetError) Error() string {
	mins := int(e.RetryAfter.Round(time.Minute) / time.Minute)
	return fmt.Sprintf("hourly Blizzard API budget of %d requests is used up; try again in about %d minute(s), or raise WOW_MAX_REQUESTS_PER_HOUR", e.Cap, max(mins, 1))
}

// limiter combines a per-second token bucket with a rolling one-hour cap.
// It never queues without bound: a caller waits at most maxWait for a slot
// and is refused at once when the hourly cap is reached.
type limiter struct {
	mu      sync.Mutex
	rate    float64 // tokens per second, also the burst size
	tokens  float64
	last    time.Time
	hourCap int
	window  []time.Time // send times within the last hour, oldest first
	maxWait time.Duration
	now     func() time.Time
	sleep   func(context.Context, time.Duration) error
}

func newLimiter(perSecond, perHour int, now func() time.Time) *limiter {
	return &limiter{
		rate:    float64(perSecond),
		tokens:  float64(perSecond),
		last:    now(),
		hourCap: perHour,
		maxWait: 5 * time.Second,
		now:     now,
		sleep:   sleepCtx,
	}
}

// Acquire reserves one request, waiting for a per-second slot if needed.
func (l *limiter) Acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	wait, err := l.reserve()
	if err != nil {
		return err
	}
	if wait > 0 {
		return l.sleep(ctx, wait)
	}
	return nil
}

func (l *limiter) reserve() (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	cutoff := now.Add(-time.Hour)
	drop := 0
	for drop < len(l.window) && !l.window[drop].After(cutoff) {
		drop++
	}
	l.window = l.window[drop:]
	if len(l.window) >= l.hourCap {
		return 0, &BudgetError{Cap: l.hourCap, RetryAfter: l.window[0].Add(time.Hour).Sub(now)}
	}

	if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens = min(l.rate, l.tokens+elapsed*l.rate)
		l.last = now
	}
	var wait time.Duration
	if l.tokens < 1 {
		wait = time.Duration((1 - l.tokens) / l.rate * float64(time.Second))
		if wait > l.maxWait {
			return 0, ErrBusy
		}
	}
	l.tokens--
	l.window = append(l.window, now.Add(wait))
	return wait, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
