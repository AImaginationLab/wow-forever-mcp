package flight

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoSharesOneCall(t *testing.T) {
	var g Group[int]
	var calls atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{})
	fn := func(context.Context) (int, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return 42, nil
	}
	var wg sync.WaitGroup
	results := make([]int, 10)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := g.Do(context.Background(), "k", fn)
			if err != nil {
				t.Error(err)
			}
			results[i] = v
		}()
	}
	<-started
	time.Sleep(20 * time.Millisecond) // let the others join
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("fn called %d times, want 1", n)
	}
	for _, v := range results {
		if v != 42 {
			t.Errorf("got %d, want 42", v)
		}
	}
}

func TestDoSharesErrors(t *testing.T) {
	var g Group[string]
	want := errors.New("boom")
	_, err := g.Do(context.Background(), "k", func(context.Context) (string, error) { return "", want })
	if !errors.Is(err, want) {
		t.Errorf("err = %v", err)
	}
	// After completion, the key is free again.
	v, err := g.Do(context.Background(), "k", func(context.Context) (string, error) { return "ok", nil })
	if err != nil || v != "ok" {
		t.Errorf("second call = %q, %v", v, err)
	}
}

func TestWaiterCancellation(t *testing.T) {
	var g Group[int]
	release := make(chan struct{})
	started := make(chan struct{})
	go g.Do(context.Background(), "k", func(context.Context) (int, error) {
		close(started)
		<-release
		return 1, nil
	})
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := g.Do(ctx, "k", func(context.Context) (int, error) { return 2, nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	close(release)
}

func TestLeaderCancelDoesNotCancelShared(t *testing.T) {
	var g Group[int]
	release := make(chan struct{})
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	var leaderErr error
	done := make(chan struct{})
	go func() {
		_, leaderErr = g.Do(ctx, "k", func(c context.Context) (int, error) {
			close(started)
			<-release
			return 7, c.Err()
		})
		close(done)
	}()
	<-started
	cancel() // the leader goes away
	<-done
	if !errors.Is(leaderErr, context.Canceled) {
		t.Errorf("leader err = %v", leaderErr)
	}
	// A follower joining now still gets the shared result.
	resCh := make(chan int)
	go func() {
		v, _ := g.Do(context.Background(), "k", func(context.Context) (int, error) { return -1, nil })
		resCh <- v
	}()
	time.Sleep(10 * time.Millisecond)
	close(release)
	if v := <-resCh; v != 7 {
		t.Errorf("follower got %d, want 7", v)
	}
}

func TestPanicBecomesError(t *testing.T) {
	var g Group[int]
	_, err := g.Do(context.Background(), "k", func(context.Context) (int, error) { panic("bad") })
	if err == nil {
		t.Fatal("want error from panicking fn")
	}
}

func TestCancelledCallerStartsNothing(t *testing.T) {
	var g Group[int]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	_, err := g.Do(ctx, "k", func(context.Context) (int, error) { called = true; return 1, nil })
	if !errors.Is(err, context.Canceled) || called {
		t.Errorf("err=%v called=%v; a done caller must not start a call", err, called)
	}
}

func TestPanicValueNeverInError(t *testing.T) {
	var logs strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(old)
	var g Group[int]
	_, err := g.Do(context.Background(), "k", func(context.Context) (int, error) { panic("token=s3cr3t") })
	if err == nil || err.Error() != "internal error" {
		t.Errorf("err = %v, want exactly \"internal error\"", err)
	}
	if strings.Contains(logs.String(), "s3cr3t") || !strings.Contains(logs.String(), "string") {
		t.Errorf("log must name the panic type only: %q", logs.String())
	}
}
