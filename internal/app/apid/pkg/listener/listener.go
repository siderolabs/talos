// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package listener provides network listeners for apid.
package listener

import (
	"context"
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// Listen creates a TCP listener on the address.
//
// If ifIndex is not zero, the listener is bound to the network interface with that index
// (SO_BINDTOIFINDEX), so that the kernel accepts connections only if they arrive via that interface,
// even if the destination address is reachable via other interfaces (IPv6 on Linux follows the weak host model).
func Listen(ctx context.Context, address string, ifIndex uint32) (net.Listener, error) {
	var lc net.ListenConfig

	if ifIndex != 0 {
		lc.Control = func(_, _ string, c syscall.RawConn) error {
			var sockErr error

			if err := c.Control(func(fd uintptr) {
				sockErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BINDTOIFINDEX, int(ifIndex))
			}); err != nil {
				return err
			}

			if sockErr != nil {
				return fmt.Errorf("error binding to interface index %d: %w", ifIndex, sockErr)
			}

			return nil
		}
	}

	return lc.Listen(ctx, "tcp", address)
}
