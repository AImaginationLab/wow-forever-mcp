package blizzard

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestHourlyCap(t *testing.T) {
	clk := newFakeClock()
	l := newLimiter(1000, 3, clk.Now)
	l.sleep = func(context.Context, time.Duration) error { return nil }
	ctx := context.Background()
	for i := range 3 {
		if err := l.Acquire(ctx); err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		clk.Advance(10 * time.Minute)
	}
	err := l.Acquire(ctx)
	var be *BudgetError
	if !errors.As(err, &be) {
		t.Fatalf("want BudgetError, got %v", err)
	}
	if be.RetryAfter != 30*time.Minute {
		t.Errorf("retry after = %v, want 30m", be.RetryAfter)
	}
	if !strings.Contains(err.Error(), "WOW_MAX_REQUESTS_PER_HOUR") {
		t.Errorf("message should name the setting: %v", err)
	}
	clk.Advance(30*time.Minute + time.Second) // the first request leaves the window
	if err := l.Acquire(ctx); err != nil {
		t.Errorf("after the window moved: %v", err)
	}
}

func TestTokenBucketPaces(t *testing.T) {
	clk := newFakeClock()
	l := newLimiter(2, 1000, clk.Now)
	var slept []time.Duration
	l.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		clk.Advance(d)
		return nil
	}
	ctx := context.Background()
	for range 4 {
		if err := l.Acquire(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Burst of 2, then one every 500ms.
	if len(slept) != 2 || slept[0] != 500*time.Millisecond || slept[1] != 500*time.Millisecond {
		t.Errorf("slept %v, want [500ms 500ms]", slept)
	}
}

func TestBucketRejectsLongQueue(t *testing.T) {
	clk := newFakeClock()
	l := newLimiter(1, 1000, clk.Now)
	l.maxWait = 2 * time.Second
	l.sleep = func(context.Context, time.Duration) error { return nil } // time stands still
	ctx := context.Background()
	var busy int
	for range 10 {
		if err := l.Acquire(ctx); errors.Is(err, ErrBusy) {
			busy++
		}
	}
	// 1 immediate + 2 reserved within 2s; the rest are refused, not queued.
	if busy != 7 {
		t.Errorf("busy = %d, want 7", busy)
	}
}

func TestAcquireHonoursContext(t *testing.T) {
	l := newLimiter(1, 1000, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	if err := l.Acquire(ctx); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := l.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
}
