// Package flight is a small generic singleflight: concurrent calls with the
// same key share one execution and its result.
package flight

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

type call[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// Group deduplicates concurrent calls by key. The zero value is ready to use.
type Group[T any] struct {
	mu    sync.Mutex
	calls map[string]*call[T]
}

// Do runs fn once for all concurrent callers with the same key.
//
// fn runs with a context that keeps ctx's values but is not cancelled when
// any one caller gives up, so a cancelled caller cannot fail the others; fn
// must apply its own timeouts. Each caller stops waiting when its own ctx ends,
// and a caller whose ctx is already done starts nothing.
func (g *Group[T]) Do(ctx context.Context, key string, fn func(context.Context) (T, error)) (T, error) {
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err // never start work for a caller that has gone
	}
	g.mu.Lock()
	if g.calls == nil {
		g.calls = map[string]*call[T]{}
	}
	c, ok := g.calls[key]
	if !ok {
		c = &call[T]{done: make(chan struct{})}
		g.calls[key] = c
		go g.run(context.WithoutCancel(ctx), key, c, fn)
	}
	g.mu.Unlock()

	select {
	case <-c.done:
		return c.val, c.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (g *Group[T]) run(ctx context.Context, key string, c *call[T], fn func(context.Context) (T, error)) {
	defer func() {
		// A panic in fn runs in this goroutine and would kill the process;
		// report it to the callers instead.
		if r := recover(); r != nil {
			// The panic value may hold request data: log its type only, and
			// give callers a generic error.
			slog.Error("panic in a shared call", "panic_type", fmt.Sprintf("%T", r))
			var zero T
			c.val, c.err = zero, errors.New("internal error")
		}
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(c.done)
	}()
	c.val, c.err = fn(ctx)
}
