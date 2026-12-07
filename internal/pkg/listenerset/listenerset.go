// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package listenerset

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
)

// listenRetryInterval is the delay between attempts to listen on an address which is not bindable yet.
const listenRetryInterval = 100 * time.Millisecond

// Server is the part of a gRPC or HTTP server used by the listener set.
type Server interface {
	Serve(net.Listener) error
}

// Set keeps one listener per address of a gRPC server in sync with the list of addresses.
//
// Listening on an address which is not usable yet (e.g. an IPv6 address still tentative because of DAD) is retried until it succeeds or the address is removed.
// Any other failure to listen or serve (e.g. address in use) is reported via Err.
type Set struct {
	server Server
	// listen opens a listener on the address.
	listen func(ctx context.Context, address netip.Addr) (net.Listener, error)
	logf   func(format string, args ...any)

	errCh chan error

	// entries and closing are accessed only by Reconcile and Close, which must not be called concurrently.
	entries map[netip.Addr]listenerEntry
	// closing holds the done channels of removed entries whose listeners might still be open.
	closing map[netip.Addr]<-chan struct{}
	ctx     context.Context //nolint:containedctx
	wg      sync.WaitGroup
}

type listenerEntry struct {
	cancel context.CancelFunc
	// done is closed once the listener is closed.
	done <-chan struct{}
}

// New creates a Set serving server on the listeners opened by listen.
func New(
	ctx context.Context,
	server Server,
	listen func(ctx context.Context, address netip.Addr) (net.Listener, error),
	logf func(format string, args ...any),
) *Set {
	return &Set{
		server:  server,
		listen:  listen,
		logf:    logf,
		errCh:   make(chan error, 1),
		entries: map[netip.Addr]listenerEntry{},
		closing: map[netip.Addr]<-chan struct{}{},
		ctx:     ctx,
	}
}

// Err returns the channel which receives the first failure to listen or to serve on any of the addresses.
func (s *Set) Err() <-chan error {
	return s.errCh
}

// Reconcile opens listeners for the new addresses, and closes the listeners of the removed ones.
// Unchanged listeners and already accepted connections are not interrupted.
func (s *Set) Reconcile(addresses []netip.Addr) {
	desired := make(map[netip.Addr]struct{}, len(addresses))

	for _, address := range addresses {
		desired[address] = struct{}{}
	}

	for address, done := range s.closing {
		select {
		case <-done:
			delete(s.closing, address)
		default:
		}
	}

	for address, entry := range s.entries {
		if _, ok := desired[address]; !ok {
			s.logf("stop listening on %s", address)

			entry.cancel()
			delete(s.entries, address)

			s.closing[address] = entry.done
		}
	}

	// iterate over the slice to start the listeners in the order of the list
	for _, address := range addresses {
		if _, ok := s.entries[address]; ok {
			continue
		}

		// the listener of a just removed entry for the same address might still be open
		prevDone := s.closing[address]
		delete(s.closing, address)

		ctx, cancel := context.WithCancel(s.ctx)
		done := make(chan struct{})
		s.entries[address] = listenerEntry{cancel: cancel, done: done}

		s.wg.Go(func() {
			defer close(done)

			s.serveAddress(ctx, address, prevDone)
		})
	}
}

// Close closes all the listeners and waits for them to stop.
func (s *Set) Close() {
	for address, entry := range s.entries {
		entry.cancel()
		delete(s.entries, address)
	}

	clear(s.closing)

	s.wg.Wait()
}

// serveAddress listens on the address once prevDone (if not nil) is closed, and serves until ctx is canceled.
func (s *Set) serveAddress(ctx context.Context, address netip.Addr, prevDone <-chan struct{}) {
	if prevDone != nil {
		// wait even if ctx is canceled: done of this entry must not be closed before the previous one,
		// the previous entry is already canceled, so it doesn't block for long
		<-prevDone

		if ctx.Err() != nil {
			return
		}
	}

	listener, err := s.listenWithRetry(ctx, address)
	if err != nil {
		if ctx.Err() == nil {
			s.reportErr(fmt.Errorf("failed to listen on %s: %w", address, err))
		}

		return
	}

	s.logf("listening on %s", listener.Addr())

	closed := make(chan struct{})

	stop := context.AfterFunc(ctx, func() {
		listener.Close() //nolint:errcheck
		close(closed)
	})

	// make sure the listener is closed on return, so the address is free to listen on again once done is closed
	defer func() {
		if stop() {
			listener.Close() //nolint:errcheck
		} else {
			<-closed
		}
	}()

	// Serve also fails when the listener is closed because the address was removed: ctx tells it apart
	err = s.server.Serve(listener)

	if ctx.Err() != nil || err == nil || errors.Is(err, grpc.ErrServerStopped) {
		return
	}

	s.reportErr(fmt.Errorf("failed to serve on %s: %w", address, err))
}

// listenWithRetry listens on the address, retrying while the address can't be bound yet (e.g. IPv6 DAD is in progress).
func (s *Set) listenWithRetry(ctx context.Context, address netip.Addr) (net.Listener, error) {
	for {
		listener, err := s.listen(ctx, address)
		if err == nil || !errors.Is(err, syscall.EADDRNOTAVAIL) {
			return listener, err
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(listenRetryInterval):
		}
	}
}

// reportErr reports the error, only the first one is kept.
func (s *Set) reportErr(err error) {
	select {
	case s.errCh <- err:
	default:
	}
}
