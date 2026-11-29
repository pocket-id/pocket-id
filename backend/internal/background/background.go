// Package background tracks the requests and the work they leave running after they responded, such as sending an email, so shutdown can wait for both
package background

import (
	"context"
	"sync"
)

var (
	mu      sync.Mutex
	running int
	// idle is closed while no work runs, and replaced once work starts again
	idle = closedChannel()
)

// Go runs fn in the background
// Unlike a sync.WaitGroup, it may start work while Wait waits, which an actor still running during shutdown can do
func Go(fn func()) {
	start()
	go func() {
		defer done()
		fn()
	}()
}

// Do runs fn, such as serving a request, and counts it as work Wait waits for
func Do(fn func()) {
	start()
	defer done()
	fn()
}

// Wait waits until no work runs anymore, or until ctx ends
// Work that starts after Wait saw none running isn't waited for
func Wait(ctx context.Context) error {
	mu.Lock()
	finished := idle
	mu.Unlock()

	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func start() {
	mu.Lock()
	defer mu.Unlock()
	if running == 0 {
		idle = make(chan struct{})
	}
	running++
}

func done() {
	mu.Lock()
	defer mu.Unlock()
	running--
	if running == 0 {
		close(idle)
	}
}

func closedChannel() chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}
