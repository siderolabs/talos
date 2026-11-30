// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package listener_test

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/apid/pkg/listener"
)

func loopbackIndex(t *testing.T) uint32 {
	t.Helper()

	ifaces, err := net.Interfaces()
	require.NoError(t, err)

	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			return uint32(iface.Index)
		}
	}

	t.Skip("no loopback interface")

	return 0
}

func nonLoopbackIndex(t *testing.T) uint32 {
	t.Helper()

	ifaces, err := net.Interfaces()
	require.NoError(t, err)

	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback == 0 {
			return uint32(iface.Index)
		}
	}

	t.Skip("no non-loopback interface")

	return 0
}

func dial(t *testing.T, addr net.Addr) error {
	t.Helper()

	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", addr.String())
	if err != nil {
		return err
	}

	return conn.Close()
}

func TestListenUnbound(t *testing.T) {
	t.Parallel()

	l, err := listener.Listen(t.Context(), "127.0.0.1:0", 0)
	require.NoError(t, err)

	t.Cleanup(func() { l.Close() }) //nolint:errcheck

	assert.NoError(t, dial(t, l.Addr()))
}

func TestListenBoundToArrivalInterface(t *testing.T) {
	t.Parallel()

	// local connections arrive via the loopback interface
	l, err := listener.Listen(t.Context(), "127.0.0.1:0", loopbackIndex(t))
	require.NoError(t, err)

	t.Cleanup(func() { l.Close() }) //nolint:errcheck

	assert.NoError(t, dial(t, l.Addr()))
}

func TestListenBoundToOtherInterface(t *testing.T) {
	t.Parallel()

	// the destination address is local, but the connection arrives via the loopback interface,
	// so the listener bound to another interface should not accept it
	l, err := listener.Listen(t.Context(), "127.0.0.1:0", nonLoopbackIndex(t))
	require.NoError(t, err)

	t.Cleanup(func() { l.Close() }) //nolint:errcheck

	assert.Error(t, dial(t, l.Addr()))
}

func TestListenNonExistentInterface(t *testing.T) {
	t.Parallel()

	// the kernel doesn't validate the interface index, but the listener fails closed: no connections are accepted
	l, err := listener.Listen(t.Context(), "127.0.0.1:0", 1<<31-1)
	require.NoError(t, err)

	t.Cleanup(func() { l.Close() }) //nolint:errcheck

	assert.Error(t, dial(t, l.Addr()))
}
