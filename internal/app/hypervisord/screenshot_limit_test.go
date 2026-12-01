// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord //nolint:testpackage // to test the unexported screenshot limiter without exporting test-only APIs

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// waitQueued waits until n requests are waiting in l.
func waitQueued(t *testing.T, l *screenshotLimiter, n int) {
	t.Helper()

	require.Eventually(t, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()

		return l.queued == n
	}, 10*time.Second, time.Millisecond)
}

// goAcquire waits for a turn of vm in a goroutine tracked by wg, runs during it, then ends it.
func goAcquire(t *testing.T, wg *sync.WaitGroup, l *screenshotLimiter, vm string, during func()) {
	wg.Go(func() {
		_, release, err := l.acquire(t.Context(), vm)
		if err != nil {
			t.Error(err)

			return
		}

		defer release()

		during()
	})
}

func TestScreenshotLimiterConcurrency(t *testing.T) {
	for _, tt := range []struct {
		name       string
		concurrent int
		vm         func(i int) string
		expected   int
	}{
		{"other virtual machines run up to the limit", 2, func(i int) string { return fmt.Sprintf("vm%d", i) }, 2},
		{"a virtual machine runs one at a time", 4, func(int) string { return "vm0" }, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newScreenshotLimiter(tt.concurrent, maxQueuedScreenshots, time.Minute)

			var (
				mu            sync.Mutex
				running, peak int
				wg            sync.WaitGroup
			)

			for i := range 12 {
				goAcquire(t, &wg, l, tt.vm(i), func() {
					mu.Lock()
					running++
					peak = max(peak, running)
					mu.Unlock()

					time.Sleep(5 * time.Millisecond)

					mu.Lock()
					running--
					mu.Unlock()
				})
			}

			wg.Wait()

			require.Equal(t, tt.expected, peak)
			require.Empty(t, l.vms, "virtual machines without requests are dropped")
		})
	}
}

// TestScreenshotLimiterOrder checks that waiting requests are served in order of arrival: per virtual machine, and
// overall among those whose virtual machine is free.
func TestScreenshotLimiterOrder(t *testing.T) {
	for _, tt := range []struct {
		name string
		vm   func(i int) string
	}{
		{"same virtual machine", func(int) string { return "vm0" }},
		{"other virtual machines", func(i int) string { return fmt.Sprintf("vm%d", i+1) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newScreenshotLimiter(1, maxQueuedScreenshots, time.Minute)

			_, release, err := l.acquire(t.Context(), "vm0")
			require.NoError(t, err)

			var (
				order []int // appended to only during a turn, one at a time
				wg    sync.WaitGroup
			)

			for i := range 10 {
				goAcquire(t, &wg, l, tt.vm(i), func() { order = append(order, i) })
				waitQueued(t, l, i+1)
			}

			release()
			wg.Wait()

			require.Equal(t, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, order)
		})
	}
}

func TestScreenshotLimiterQueueFull(t *testing.T) {
	l := newScreenshotLimiter(1, 2, time.Minute)

	_, release, err := l.acquire(t.Context(), "vm0")
	require.NoError(t, err)

	var wg sync.WaitGroup

	for i := range 2 {
		goAcquire(t, &wg, l, fmt.Sprintf("vm%d", i+1), func() {})
	}

	waitQueued(t, l, 2)

	_, _, err = l.acquire(t.Context(), "vm3")
	require.ErrorIs(t, err, errScreenshotQueueFull)
	require.Equal(t, codes.ResourceExhausted, status.Code(screenshotError(err)))

	release()
	wg.Wait()

	// Once the queue drains, requests are accepted again.
	_, release, err = l.acquire(t.Context(), "vm3")
	require.NoError(t, err)

	release()
	require.Empty(t, l.vms)
}

func TestScreenshotLimiterCanceled(t *testing.T) {
	l := newScreenshotLimiter(1, maxQueuedScreenshots, time.Minute)

	for _, tt := range []struct {
		name string
		vm   string // the virtual machine of the canceled request; vm0 holds the only turn
	}{
		{"waiting for its virtual machine", "vm0"},
		{"waiting for a global turn", "vm1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, release, err := l.acquire(t.Context(), "vm0")
			require.NoError(t, err)

			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)

			go func() {
				_, _, err := l.acquire(ctx, tt.vm)
				done <- err
			}()

			waitQueued(t, l, 1)
			cancel()

			require.ErrorIs(t, <-done, context.Canceled)
			waitQueued(t, l, 0)

			release()
			require.Empty(t, l.vms)

			// The canceled request left no turn held.
			_, release, err = l.acquire(t.Context(), tt.vm)
			require.NoError(t, err)

			release()
		})
	}
}
