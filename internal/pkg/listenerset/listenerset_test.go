// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package listenerset_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/listenerset"
)

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

// fakeListener blocks in Accept until closed.
type fakeListener struct {
	addr   string
	closed chan struct{}
	once   sync.Once
}

func (l *fakeListener) Accept() (net.Conn, error) {
	<-l.closed

	return nil, net.ErrClosed
}

func (l *fakeListener) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

func (l *fakeListener) Addr() net.Addr { return fakeAddr(l.addr) }

func (l *fakeListener) isClosed() bool {
	select {
	case <-l.closed:
		return true
	default:
		return false
	}
}

// fakeServer serves each listener until it is closed, as gRPC server does.
type fakeServer struct{}

func (fakeServer) Serve(l net.Listener) error {
	_, err := l.Accept()

	return err
}

type fakeNet struct {
	mu   sync.Mutex
	fail map[string]bool
	// notBindable is the number of attempts to listen on the address failing with EADDRNOTAVAIL.
	notBindable map[string]int
	listeners   map[string][]*fakeListener
}

func addrs(addresses ...string) []netip.Addr {
	return xslices.Map(addresses, netip.MustParseAddr)
}

func newFakeNet() *fakeNet {
	return &fakeNet{
		fail:        map[string]bool{},
		notBindable: map[string]int{},
		listeners:   map[string][]*fakeListener{},
	}
}

func (f *fakeNet) listen(_ context.Context, addr netip.Addr) (net.Listener, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	address := addr.String()

	if f.notBindable[address] > 0 {
		f.notBindable[address]--

		return nil, syscall.EADDRNOTAVAIL
	}

	if f.fail[address] {
		return nil, errors.New("address already in use")
	}

	// as the kernel does, refuse to listen while the previous listener on the address is still open
	if ls := f.listeners[address]; len(ls) > 0 && !ls[len(ls)-1].isClosed() {
		return nil, syscall.EADDRINUSE
	}

	l := &fakeListener{addr: address, closed: make(chan struct{})}
	f.listeners[address] = append(f.listeners[address], l)

	return l, nil
}

// opened returns the number of listeners ever opened on the address.
func (f *fakeNet) opened(address string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.listeners[address])
}

// active reports whether the latest listener of each address is open.
func (f *fakeNet) active(addresses ...string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, address := range addresses {
		ls := f.listeners[address]
		if len(ls) == 0 || ls[len(ls)-1].isClosed() {
			return false
		}
	}

	return true
}

func (f *fakeNet) eventuallyActive(t *testing.T, addresses ...string) {
	t.Helper()

	require.Eventually(t, func() bool { return f.active(addresses...) }, 5*time.Second, time.Millisecond)
}

func newTestSet(t *testing.T, fn *fakeNet) *listenerset.Set {
	t.Helper()

	set := listenerset.New(t.Context(), fakeServer{}, fn.listen, t.Logf)

	t.Cleanup(set.Close)

	return set
}

func TestSetReconcile(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	set := newTestSet(t, fn)

	set.Reconcile(addrs("127.0.0.1", "10.0.0.2"))

	fn.eventuallyActive(t, "127.0.0.1", "10.0.0.2")

	// an address is replaced: the unchanged one is not reopened, the removed one is closed
	set.Reconcile(addrs("127.0.0.1", "2001:db8::2"))

	require.Eventually(t, func() bool {
		return !fn.active("10.0.0.2") && fn.active("2001:db8::2")
	}, 5*time.Second, time.Millisecond)

	assert.Equal(t, 1, fn.opened("127.0.0.1"), "unchanged address must keep its listener")
	assert.True(t, fn.active("127.0.0.1"))

	// the same list again is a no-op
	set.Reconcile(addrs("127.0.0.1", "2001:db8::2"))
	set.Reconcile(addrs("127.0.0.1", "2001:db8::2", "127.0.0.1"))

	assert.Equal(t, 1, fn.opened("2001:db8::2"))
}

func TestSetReportsListenFailure(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	fn.fail["10.0.0.2"] = true

	set := newTestSet(t, fn)

	set.Reconcile(addrs("127.0.0.1", "10.0.0.2"))

	select {
	case err := <-set.Err():
		require.ErrorContains(t, err, "failed to listen on 10.0.0.2")
	case <-time.After(5 * time.Second):
		t.Fatal("listen failure was not reported")
	}

	// the failure doesn't affect the other addresses
	fn.eventuallyActive(t, "127.0.0.1")
}

func TestSetClose(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	set := newTestSet(t, fn)

	set.Reconcile(addrs("127.0.0.1", "10.0.0.2"))

	fn.eventuallyActive(t, "127.0.0.1", "10.0.0.2")

	set.Close()

	assert.False(t, fn.active("127.0.0.1"))
	assert.False(t, fn.active("10.0.0.2"))
}

func TestSetReportsServeFailure(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	set := newTestSet(t, fn)

	set.Reconcile(addrs("127.0.0.1"))

	fn.eventuallyActive(t, "127.0.0.1")

	// the listener dies on its own (not removed from the list): the failure is reported
	fn.mu.Lock()
	first := fn.listeners["127.0.0.1"][0]
	fn.mu.Unlock()

	first.Close() //nolint:errcheck

	select {
	case err := <-set.Err():
		require.ErrorContains(t, err, "failed to serve on 127.0.0.1")
	case <-time.After(5 * time.Second):
		t.Fatal("serve failure was not reported")
	}
}

func TestSetRemovedAddressIsNotReported(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	set := newTestSet(t, fn)

	set.Reconcile(addrs("10.0.0.2"))

	fn.eventuallyActive(t, "10.0.0.2")

	set.Reconcile(nil)
	set.Close() // waits for the stopped listener goroutine

	assert.False(t, fn.active("10.0.0.2"))

	select {
	case err := <-set.Err():
		t.Fatalf("unexpected error: %s", err)
	default:
	}
}

func TestSetReaddRemovedAddress(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	set := newTestSet(t, fn)

	for range 100 {
		set.Reconcile(addrs("10.0.0.2"))
		// removed and added back right away, while the previous listener might still be open
		set.Reconcile(nil)
		set.Reconcile(addrs("10.0.0.2"))

		fn.eventuallyActive(t, "10.0.0.2")

		select {
		case err := <-set.Err():
			t.Fatalf("unexpected error: %s", err)
		default:
		}

		set.Reconcile(nil)
	}
}

func TestSetRetryNotBindable(t *testing.T) {
	t.Parallel()

	fn := newFakeNet()
	fn.notBindable["2001:db8::2"] = 3

	set := newTestSet(t, fn)

	set.Reconcile(addrs("2001:db8::2"))

	// DAD in progress: listening is retried until the address becomes bindable, without reporting an error
	fn.eventuallyActive(t, "2001:db8::2")

	select {
	case err := <-set.Err():
		t.Fatalf("unexpected error: %s", err)
	default:
	}
}
