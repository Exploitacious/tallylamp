package img

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// flight runs one job per key at a time and gives its result to everyone who
// asked. The job runs on the service's context, so one browser leaving does not
// cancel the others' picture; it can see whether anyone is still waiting.
type flight[T any] struct {
	mu    sync.Mutex
	calls map[string]*call[T]
}

type call[T any] struct {
	done    chan struct{}
	waiters atomic.Int32
	val     T
	err     error
}

// errAbandoned ends a job nobody was waiting for any more.
var errAbandoned = errors.New("img: nobody is waiting")

// do returns the result of the job for key, starting one when none runs. wanted
// says whether the caller still has a use for it, which is what justifies
// starting over after joining a job that was just given up.
func (f *flight[T]) do(ctx context.Context, key string, wanted func() bool, start func(func()), job func(waiting func() bool) (T, error)) (T, error) {
	for {
		f.mu.Lock()
		c := f.calls[key]
		if c == nil {
			c = &call[T]{done: make(chan struct{})}
			if f.calls == nil {
				f.calls = map[string]*call[T]{}
			}
			f.calls[key] = c
			c.waiters.Add(1)
			start(func() {
				c.val, c.err = job(func() bool { return c.waiters.Load() > 0 })
				f.mu.Lock()
				delete(f.calls, key)
				f.mu.Unlock()
				close(c.done)
			})
		} else {
			c.waiters.Add(1)
		}
		f.mu.Unlock()

		select {
		case <-c.done:
			if errors.Is(c.err, errAbandoned) && ctx.Err() == nil && wanted() {
				continue
			}
			return c.val, c.err
		case <-ctx.Done():
			c.waiters.Add(-1)
			var zero T
			return zero, ctx.Err()
		}
	}
}
