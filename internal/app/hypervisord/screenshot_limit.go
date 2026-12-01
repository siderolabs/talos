// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
)

// screenshotTurnTimeout bounds a screenshot from its turn to the end of its stream, beyond the capture timeout of
// the domain connector, to leave time to stream the image.
const screenshotTurnTimeout = 60 * time.Second

// maxQueuedScreenshots bounds the screenshot requests waiting for their turn; each holds only a goroutine and a stream.
const maxQueuedScreenshots = 1000

// maxConcurrentScreenshots bounds the screenshots captured at once. Scaling takes machined's CPU, capped by
// constants.MachinedMaxProcs: half of it is left to controllers and the API.
func maxConcurrentScreenshots() int {
	return max(1, runtime.GOMAXPROCS(0)/2)
}

// WithScreenshotConcurrency sets how many screenshots are captured at once, instead of deriving it from GOMAXPROCS.
func WithScreenshotConcurrency(n int) ServiceOption {
	return func(s *Service) {
		s.screenshotTurns = newScreenshotLimiter(n, maxQueuedScreenshots, screenshotTurnTimeout)
	}
}

var errScreenshotQueueFull = errors.New("too many screenshot requests are queued")

// screenshotLimiter serves screenshots in order of arrival: one at a time per virtual machine, so that a guest is
// not stalled by back-to-back screen dumps, and a few at a time overall. Requests beyond the limits wait.
type screenshotLimiter struct {
	all       *semaphore.Weighted
	maxQueued int
	turn      time.Duration

	mu     sync.Mutex
	queued int
	vms    map[string]*vmScreenshots
}

// vmScreenshots serializes the screenshots of a virtual machine. It is dropped once no request refers to it.
type vmScreenshots struct {
	turn *semaphore.Weighted
	refs int
}

func newScreenshotLimiter(concurrent, maxQueued int, turn time.Duration) *screenshotLimiter {
	return &screenshotLimiter{
		all:       semaphore.NewWeighted(int64(concurrent)),
		maxQueued: maxQueued,
		turn:      turn,
		vms:       make(map[string]*vmScreenshots),
	}
}

// acquire waits for the turn of a screenshot of the virtual machine vm. It returns the context of the turn, done
// once the turn times out, and the function which ends it. It returns errScreenshotQueueFull if too many requests
// are waiting, or the error of ctx once it is done.
func (l *screenshotLimiter) acquire(ctx context.Context, vm string) (context.Context, func(), error) {
	l.mu.Lock()

	if l.queued >= l.maxQueued {
		l.mu.Unlock()

		return nil, nil, errScreenshotQueueFull
	}

	l.queued++

	slot := l.vms[vm]
	if slot == nil {
		slot = &vmScreenshots{turn: semaphore.NewWeighted(1)}
		l.vms[vm] = slot
	}

	slot.refs++

	l.mu.Unlock()

	// The virtual machine's turn comes first, so that a request waiting behind another one of the same virtual
	// machine does not hold a global slot.
	if err := slot.turn.Acquire(ctx, 1); err != nil {
		l.leave(vm, slot, true)

		return nil, nil, err
	}

	if err := l.all.Acquire(ctx, 1); err != nil {
		slot.turn.Release(1)
		l.leave(vm, slot, true)

		return nil, nil, err
	}

	l.mu.Lock()
	l.queued--
	l.mu.Unlock()

	var once sync.Once

	release := func() {
		once.Do(func() {
			l.all.Release(1)
			slot.turn.Release(1)
			l.leave(vm, slot, false)
		})
	}

	// A turn is bounded, so that a client which stops reading cannot hold it: once over, its context is canceled
	// and the turn passed on, even while a send is still blocked.
	ctx, cancel := context.WithTimeout(ctx, l.turn)
	stop := context.AfterFunc(ctx, release)

	return ctx, func() {
		stop()
		cancel()
		release()
	}, nil
}

// leave drops a request's reference to slot, and its place in the queue if it was still waiting.
func (l *screenshotLimiter) leave(vm string, slot *vmScreenshots, waiting bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if waiting {
		l.queued--
	}

	if slot.refs--; slot.refs == 0 {
		delete(l.vms, vm)
	}
}
