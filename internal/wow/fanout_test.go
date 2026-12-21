package wow

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzardtest"
)

func TestFanOutAllOK(t *testing.T) {
	var n atomic.Int32
	r := fanOut(context.Background(), 20, func(context.Context, int) error { n.Add(1); return nil })
	if n.Load() != 20 || r.done != 20 || r.failed != 0 || r.stopped != "" || len(r.notes("lookups")) != 0 {
		t.Errorf("result %+v, ran %d", r, n.Load())
	}
}

func TestFanOutStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var n atomic.Int32
	r := fanOut(ctx, 100, func(context.Context, int) error {
		if n.Add(1) == 1 {
			cancel()
		}
		time.Sleep(time.Millisecond)
		return nil
	})
	if got := n.Load(); got > lookupWorkers+1 {
		t.Errorf("ran %d after cancel; dispatching must stop", got)
	}
	if !strings.Contains(strings.Join(r.notes("lookups"), " "), "cancel") {
		t.Errorf("notes: %v", r.notes("lookups"))
	}
}

func TestFanOutStopsAfterConsecutiveErrors(t *testing.T) {
	var n atomic.Int32
	boom := errors.New("connection reset")
	r := fanOut(context.Background(), 100, func(context.Context, int) error { n.Add(1); return boom })
	if got := n.Load(); got > maxConsecutiveErrors+lookupWorkers {
		t.Errorf("ran %d; must stop after %d errors in a row", got, maxConsecutiveErrors)
	}
	notes := strings.Join(r.notes("lookups"), " ")
	if !strings.Contains(notes, "in a row") || !strings.Contains(notes, "connection reset") {
		t.Errorf("notes: %q", notes)
	}
}

func TestFanOutNotFoundIsNotAnOutage(t *testing.T) {
	var n atomic.Int32
	r := fanOut(context.Background(), 30, func(context.Context, int) error { n.Add(1); return blizzard.ErrNotFound })
	if n.Load() != 30 || r.stopped != "" || r.failed != 30 {
		t.Errorf("ran %d, result %+v", n.Load(), r)
	}
}

func TestFanOutDeadline(t *testing.T) {
	old := callDeadline
	callDeadline = 30 * time.Millisecond
	defer func() { callDeadline = old }()
	var n atomic.Int32
	r := fanOut(context.Background(), 1000, func(ctx context.Context, _ int) error {
		n.Add(1)
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
		}
		return nil
	})
	if n.Load() >= 1000 || !strings.Contains(strings.Join(r.notes("lookups"), " "), "time limit") {
		t.Errorf("ran %d, notes %v", n.Load(), r.notes("lookups"))
	}
}

func TestFanOutPanicBecomesError(t *testing.T) {
	r := fanOut(context.Background(), 3, func(_ context.Context, i int) error {
		if i == 1 {
			panic("bad data")
		}
		return nil
	})
	if r.failed != 1 || r.done != 3 {
		t.Errorf("result %+v", r)
	}
}

func TestCancelledCallMakesNoRequests(t *testing.T) {
	s, fake := newService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.CharacterCrafts(ctx, blizzardtest.Character, 1, house, 15, 100); !errors.Is(err, context.Canceled) {
		t.Errorf("crafts: %v", err)
	}
	if _, err := s.Equipment(ctx, blizzardtest.Character); !errors.Is(err, context.Canceled) {
		t.Errorf("equipment: %v", err)
	}
	if _, err := s.VendorFlips(ctx, 1, house, 1, 25); !errors.Is(err, context.Canceled) {
		t.Errorf("flips: %v", err)
	}
	if n := fake.Total(); n != 0 {
		t.Errorf("%d HTTP requests for cancelled calls, want 0", n)
	}
}

func TestNotFoundLookupsAreCached(t *testing.T) {
	s, fake := newService(t)
	ctx := context.Background()
	for range 3 {
		if _, err := s.Item(ctx, blizzardtest.ItemFallback); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Item(ctx, blizzardtest.ItemUnknown); !errors.Is(err, blizzard.ErrNotFound) {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		ns   string
		id   string
		want int
	}{
		{"static-forever-us", "1004", 1}, {"static-classic1x-us", "1004", 1}, {"static-us", "1004", 0},
		{"static-forever-us", "9999", 1}, {"static-classic1x-us", "9999", 1}, {"static-us", "9999", 1},
	} {
		if n := fake.Hits(c.ns, "/data/wow/item/"+c.id); n != c.want {
			t.Errorf("%s item %s: %d requests, want %d", c.ns, c.id, n, c.want)
		}
	}
}
