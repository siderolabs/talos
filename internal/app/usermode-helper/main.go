// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package main implements the kernel static usermode helper.
//
// The kernel executes this binary (CONFIG_STATIC_USERMODEHELPER_PATH) for every usermode helper it wants to run,
// with the path of the requested helper as argv[0].
//
// Unprivileged workloads can make the kernel spawn the helper (e.g. by creating a socket of an unsupported family),
// so it should be cheap to start: keep the dependencies to the minimum, machined API clients don't belong here.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/siderolabs/go-kmsg"
	"golang.org/x/sys/unix"

	"github.com/siderolabs/talos/internal/app/modprobe"
)

// machinedPath is the path to the machined binary.
const machinedPath = "/sbin/init"

func main() {
	name := filepath.Base(os.Args[0])

	// the helper has no console, so log to kmsg to make the result visible in `talosctl dmesg`
	kmsg.SetupLogger(nil, name, nil) //nolint:errcheck // best effort logging to kmsg

	switch name {
	case "modprobe":
		// The invocation itself is not logged, as userspace triggers requests for subsystem aliases
		// (e.g. a socket of an unsupported family) which are refused silently, like `modprobe -q` does.
		modprobe.Main(os.Args)
	case "poweroff", "shutdown", "reboot":
		// These are handled by machined, which dispatches on argv[0] as well, and only authorizes its own
		// binary to call the API as the usermode helper, so replace this process with it.
		err := unix.Exec(machinedPath, os.Args, os.Environ())

		log.Fatalf("error executing %q as %q: %s", machinedPath, os.Args[0], err)
	default:
		log.Fatalf("unknown usermode helper %q (args %v)", os.Args[0], os.Args[1:])
	}
}
