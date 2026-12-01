// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build linux

package mount

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// mountHungFUSE mounts a FUSE filesystem without a server on target.
//
// The init request is never answered, so any operation on the filesystem (e.g. opening it to
// sync it before unmounting) blocks until the connection is aborted by an unmount with
// the force flag.
func mountHungFUSE(t *testing.T, target string) {
	t.Helper()

	fuseFD, err := unix.Open("/dev/fuse", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skipf("FUSE is not available: %v", err)
	}

	t.Cleanup(func() { unix.Close(fuseFD) }) //nolint:errcheck

	if err = unix.Mount("hung", target, "fuse", 0, fmt.Sprintf("fd=%d,rootmode=40000,user_id=0,group_id=0", fuseFD)); err != nil {
		if err == unix.ENODEV {
			t.Skip("FUSE is not available")
		}

		require.NoError(t, err)
	}

	t.Cleanup(func() { unix.Unmount(target, unix.MNT_DETACH) }) //nolint:errcheck
}

func isMountPoint(t *testing.T, target string) bool {
	t.Helper()

	f, err := os.Open("/proc/self/mounts")
	require.NoError(t, err)

	defer f.Close() //nolint:errcheck

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if fields := strings.Fields(scanner.Text()); len(fields) >= 2 && fields[1] == target {
			return true
		}
	}

	require.NoError(t, scanner.Err())

	return false
}

// shortenUnmountTimeouts overrides the package-level unmount timeouts for the duration of the test.
func shortenUnmountTimeouts(t *testing.T) {
	t.Helper()

	origTimeout, origForceTimeout := unmountTimeout, unmountForceTimeout
	unmountTimeout, unmountForceTimeout = time.Second, time.Second

	t.Cleanup(func() { unmountTimeout, unmountForceTimeout = origTimeout, origForceTimeout })
}

//nolint:paralleltest // overrides package-level timeouts
func TestSafeUnmountHungFilesystem(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root for mount operations")
	}

	shortenUnmountTimeouts(t)

	for _, test := range []struct {
		name      string
		recursive bool
	}{
		{name: "target"},
		{name: "submount", recursive: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := t.TempDir()
			hung := target

			if test.recursive {
				require.NoError(t, unix.Mount("tmpfs", target, "tmpfs", 0, ""))
				t.Cleanup(func() { unix.Unmount(target, unix.MNT_DETACH) }) //nolint:errcheck

				hung = filepath.Join(target, "sub")
				require.NoError(t, os.Mkdir(hung, 0o755))
			}

			mountHungFUSE(t, hung)

			var messages []string

			printer := func(format string, args ...any) {
				messages = append(messages, fmt.Sprintf(format, args...))
				t.Logf(format, args...)
			}

			require.NoError(t, SafeUnmount(t.Context(), printer, target, test.recursive, false))

			assert.False(t, isMountPoint(t, hung))
			assert.False(t, isMountPoint(t, target))

			assert.Contains(t, messages, fmt.Sprintf("unmounting %s with force", hung))
			assert.Contains(t, messages, fmt.Sprintf("lazily detaching %s", hung))
		})
	}
}

//nolint:paralleltest // overrides package-level timeouts
func TestSafeUnmountHungFilesystemCanceled(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root for mount operations")
	}

	shortenUnmountTimeouts(t)

	target := t.TempDir()

	mountHungFUSE(t, target)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	var messages []string

	printer := func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		messages = append(messages, msg)
		t.Logf("%s", msg)

		// abort the operation once the regular unmount timed out
		if msg == fmt.Sprintf("unmounting %s with force", target) {
			cancel()
		}
	}

	// the forced attempt fails (EBUSY: the abandoned sync still holds the mount) or observes
	// the cancellation, either way the target must not be detached on cancellation
	require.Error(t, SafeUnmount(ctx, printer, target, false, false))

	assert.True(t, isMountPoint(t, target))
	assert.NotContains(t, messages, fmt.Sprintf("lazily detaching %s", target))
}
